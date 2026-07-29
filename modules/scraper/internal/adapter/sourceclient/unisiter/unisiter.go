// Package unisiter scrapes uniSiter-platform (unisiter.ru) server-rendered
// catalogs (Электроснаб-Якутск). Sections live at flat /shop/<slug>/ URLs:
// a parent section renders subcategory tiles (ul.dots) without product
// cards, so the crawler descends until it reaches listing pages; listings
// paginate via ?p=N.
//
// POLITENESS CONTRACT: электроснаб-якутск.рф robots.txt sets Crawl-delay: 5
// (Yandex section) and disallows `*?p=1` (a duplicate of the parameterless
// first page) — the client sleeps `delay` before every request, fetches
// page 1 without the ?p parameter and only ever requests ?p=2+. Browser
// User-Agent, one section at a time, no parallel fetching.
package unisiter

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

const defaultDelay = 5 * time.Second // robots.txt (Yandex section): Crawl-delay: 5

// catalogRoot is the category index page. NOTE: bare /shop/ returns HTTP 404
// on uniSiter — /shop/category/ is the real catalog root with section tiles.
const catalogRoot = "/shop/category/"

// virtual pseudo-sections that duplicate products of real categories; crawling
// them wastes requests and steals the CategoryPath of the first occurrence
var skipSections = map[string]bool{
	"/shop/category/": true,
	"/shop/in_stock/": true,
}

type client struct {
	slug     string
	baseURL  string
	sections []string
	http     *http.Client
	delay    time.Duration
	slept    bool
}

// Options tune the client per shop.
type Options struct {
	// Sections are catalog section paths ("/shop/osveschenie/"). Empty slice =
	// discover top-level sections from /shop/category/ automatically.
	Sections []string
	// Delay between HTTP requests; 0 = defaultDelay.
	Delay time.Duration
}

func New(slug, baseURL string, opts Options) ports.ISourceClient {
	delay := opts.Delay
	if delay <= 0 {
		delay = defaultDelay
	}
	return &client{
		slug:     slug,
		baseURL:  strings.TrimRight(baseURL, "/"),
		sections: opts.Sections,
		http:     &http.Client{Timeout: 60 * time.Second},
		delay:    delay,
	}
}

func (c *client) StoreSlug() string { return c.slug }

// FetchCatalog walks every catalog section page by page. Any HTTP/parse error
// fails the WHOLE source: the scraper service then keeps yesterday's data,
// which beats silently swapping in a half-collected catalog.
func (c *client) FetchCatalog(ctx context.Context) ([]catalog.Product, error) {
	sections := c.sections
	if len(sections) == 0 {
		var err error
		if sections, err = c.discoverSections(ctx); err != nil {
			return nil, fmt.Errorf("discover sections: %w", err)
		}
		log.Info().Str("store", c.slug).Int("sections", len(sections)).Msg("discovered catalog sections")
	}

	seen := make(map[string]bool)
	visited := make(map[string]bool)
	var out []catalog.Product
	for _, sec := range sections {
		if err := c.fetchSection(ctx, sec, 0, seen, visited, &out); err != nil {
			return nil, fmt.Errorf("section %s: %w", sec, err)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("unisiter(%s): 0 products parsed — markup probably changed", c.slug)
	}
	return out, nil
}

// discoverSections collects top-level section tiles from the catalog root.
func (c *client) discoverSections(ctx context.Context) ([]string, error) {
	doc, err := c.get(ctx, c.baseURL+catalogRoot)
	if err != nil {
		return nil, err
	}
	sections := sectionTiles(doc)
	if len(sections) == 0 {
		return nil, fmt.Errorf("no section tiles found on %s", catalogRoot)
	}
	return sections, nil
}

// maxDepth bounds subsection descent: uniSiter section URLs are flat
// (/shop/<slug>/, no hierarchy in the path), so depth is counted per
// recursion level instead of per path segment.
const maxDepth = 6

func (c *client) fetchSection(ctx context.Context, section string, depth int, seen, visited map[string]bool, out *[]catalog.Product) error {
	section = strings.TrimRight(section, "/") + "/"
	if visited[section] || depth >= maxDepth {
		return nil
	}
	visited[section] = true

	doc, err := c.get(ctx, c.baseURL+section)
	if err != nil {
		return err
	}
	items, maxPage := ParseListing(doc, c.baseURL, sectionSlug(section))
	c.appendNew(items, seen, out)
	subs := sectionTiles(doc) // collect before pagination overwrites doc

	// robots.txt forbids ?p=1 (duplicate of the page fetched above) —
	// pagination always starts at ?p=2. maxPage comes from the first page's
	// pager, which on a "windowed" pager points at the last VISIBLE page —
	// re-read it from every page so a long section's tail isn't lost.
	for page := 2; page <= maxPage; page++ {
		doc, err = c.get(ctx, fmt.Sprintf("%s%s?p=%d", c.baseURL, section, page))
		if err != nil {
			return err
		}
		var mp int
		items, mp = ParseListing(doc, c.baseURL, sectionSlug(section))
		if len(items) == 0 { // defensive: the engine clamped the page number
			break
		}
		if mp > maxPage {
			maxPage = mp
		}
		c.appendNew(items, seen, out)
	}

	// a parent section renders subcategory tiles instead of (or alongside)
	// product cards — descend one level down
	for _, sub := range subs {
		if err := c.fetchSection(ctx, sub, depth+1, seen, visited, out); err != nil {
			return err
		}
	}
	log.Debug().Str("store", c.slug).Str("section", section).Int("pages", maxPage).Msg("section done")
	return nil
}

// sectionTiles collects subcategory tile links (ul.dots) from a category
// index page. Listing pages carry no ul.dots block, so this returns nil
// for them. Product links (/shop/goods/) and virtual sections are skipped.
func sectionTiles(doc *goquery.Document) []string {
	dedup := map[string]bool{}
	var subs []string
	doc.Find(`ul.dots a[href^="/shop/"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		href = strings.SplitN(href, "?", 2)[0]
		if strings.HasPrefix(href, "/shop/goods/") || skipSections[href] || dedup[href] {
			return
		}
		dedup[href] = true
		subs = append(subs, href)
	})
	return subs
}

func (c *client) appendNew(items []catalog.Product, seen map[string]bool, out *[]catalog.Product) {
	for _, p := range items {
		// Sections may overlap (a product listed in two sections) — first
		// occurrence wins, duplicates by ExternalID are skipped.
		if p.ExternalID != "" && seen[p.ExternalID] {
			continue
		}
		seen[p.ExternalID] = true
		*out = append(*out, p)
	}
}

func (c *client) get(ctx context.Context, urlStr string) (*goquery.Document, error) {
	// one transient-error retry: a single slow page must not fail a
	// multi-hour polite crawl of the whole source
	doc, err := c.getOnce(ctx, urlStr)
	if err != nil && ctx.Err() == nil {
		log.Warn().Str("url", urlStr).Err(err).Msg("retrying after fetch error")
		doc, err = c.getOnce(ctx, urlStr)
	}
	return doc, err
}

func (c *client) getOnce(ctx context.Context, urlStr string) (*goquery.Document, error) {
	if c.slept { // no need to wait before the very first request
		if err := sleep(ctx, c.delay); err != nil {
			return nil, err
		}
	}
	c.slept = true

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d", urlStr, resp.StatusCode)
	}
	return goquery.NewDocumentFromReader(resp.Body)
}

// sleep waits d, but returns early if the run's context is cancelled — so a
// polite delay never blocks shutdown.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ParseListing extracts product cards and the max page number from one
// listing page. Product URLs are flat (/shop/goods/<slug>-<id>) and carry
// no hierarchy, so CategoryPath is the crawled section's slug passed in as
// `category`. Exported for the golden-fixture tests.
func ParseListing(doc *goquery.Document, baseURL, category string) (items []catalog.Product, maxPage int) {
	maxPage = 1
	doc.Find(`.pagination a[href*="?p="]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if u, err := url.Parse(href); err == nil {
			if n, err := strconv.Atoi(u.Query().Get("p")); err == nil && n > maxPage {
				maxPage = n
			}
		}
	})

	doc.Find(`div.goods`).Each(func(_ int, s *goquery.Selection) {
		link := s.Find(`a[itemprop="url"]`).First()
		href, _ := link.Attr("href")
		nameEl := s.Find("span.name").First()
		// the title attribute carries the full name; the element text may
		// be shortened by the template
		name, _ := nameEl.Attr("title")
		if name == "" {
			name = nameEl.Text()
		}
		name = collapseSpaces(name)
		if name == "" || href == "" {
			return
		}

		p := catalog.Product{
			RawName:      name,
			URL:          absURL(baseURL, href),
			ExternalID:   externalID(href),
			CategoryPath: category,
		}

		// price lives in microdata: <meta itemprop="price" content="892.39">;
		// content="" = the shop does not publish a price for this item
		if raw, ok := s.Find(`.price meta[itemprop="price"]`).First().Attr("content"); ok {
			if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil && v > 0 {
				p.Price = &v
			}
		}

		// schema.org/InStock = in stock, schema.org/PreOrder = to order only
		// (the sample pages use the http:// scheme despite https:// itemtype,
		// so match by URL suffix)
		avail, _ := s.Find(`link[itemprop="availability"]`).First().Attr("content")
		p.InStock = strings.HasSuffix(avail, "/InStock")

		// exact stock amount: the buy button carries data-max-store =
		// available quantity; absent on cards without a cart widget
		if raw, ok := s.Find(`input.buy[data-max-store]`).First().Attr("data-max-store"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n >= 0 {
				p.Quantity = &n
			}
		}

		items = append(items, p)
	})
	return items, maxPage
}

// externalID: the numeric id from the product URL tail
// ("/shop/goods/drayver_71_461-31683" -> "31683").
func externalID(href string) string {
	href = strings.SplitN(href, "?", 2)[0]
	href = strings.TrimRight(href, "/")
	seg := href[strings.LastIndex(href, "/")+1:]
	if i := strings.LastIndex(seg, "-"); i >= 0 {
		return seg[i+1:]
	}
	return seg
}

// sectionSlug: "/shop/osveschenie/" -> "osveschenie".
func sectionSlug(section string) string {
	return strings.Trim(strings.TrimPrefix(strings.Trim(section, "/"), "shop/"), "/")
}

func absURL(baseURL, href string) string {
	if strings.HasPrefix(href, "http") {
		return href
	}
	return baseURL + href
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
