// Package opencarthtml scrapes OpenCart server-rendered catalogs with SEO
// URLs (Галерея напольных покрытий, якутия.галереяпола.рф).
//
// Site structure (verified live 2026-07-29):
//   - top-level categories live in the left menu `ul.box-category > li > a`,
//     rendered on every page; a top-level listing includes the products of
//     all its subcategories, so crawling the menu categories covers the
//     whole catalog (products may repeat across categories — dedup by id);
//   - cards are `.product-list > div`: name/URL in `.name a`, price text
//     "1 590.00 руб./м2" in `.price` plus a hidden input (`item_price`, or
//     `item_special` when discounted) whose value is the clean number and
//     whose data-item is the OpenCart product_id;
//   - pagination is SEO paths /<category>/pageN/ plus a `.results` line
//     "Показано с 1 по 20 из 619 (страниц: 31)"; ?limit=100 is honored and
//     cuts the page count five-fold;
//   - listings render no stock state (flooring is sold cut-to-order), so
//     every listed product counts as in stock, quantity unknown.
//
// POLITENESS CONTRACT: robots.txt is 404 (no restrictions declared) — the
// client is still polite: sleeps `delay` (default 2s) before every request,
// browser User-Agent, one page at a time, no parallel fetching, and asks
// for 100 items per page to minimize the number of requests.
package opencarthtml

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

const defaultDelay = 2 * time.Second // robots.txt is 404 — default polite delay

// pageLimit is the ?limit= value: OpenCart honors up to 100 items per page,
// which turns a 31-page category walk into 7 requests.
const pageLimit = 100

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
	// Sections are category paths ("/laminat/"). Empty slice = discover
	// top-level categories from the home page left menu automatically.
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

// FetchCatalog walks every category page by page. Any HTTP/parse error fails
// the WHOLE source: the scraper service then keeps yesterday's data, which
// beats silently swapping in a half-collected catalog.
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
	var out []catalog.Product
	for _, sec := range sections {
		if err := c.fetchSection(ctx, sec, seen, &out); err != nil {
			return nil, fmt.Errorf("section %s: %w", sec, err)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("opencarthtml(%s): 0 products parsed — markup probably changed", c.slug)
	}
	return out, nil
}

// discoverSections collects top-level category paths from the left menu of
// the home page. Subcategory links sit in nested ul.sub_category lists and
// are intentionally skipped — parent listings already include their products.
func (c *client) discoverSections(ctx context.Context) ([]string, error) {
	doc, err := c.get(ctx, c.baseURL+"/")
	if err != nil {
		return nil, err
	}
	sections := ParseSections(doc)
	if len(sections) == 0 {
		return nil, fmt.Errorf("no categories found in the home page menu")
	}
	return sections, nil
}

// ParseSections extracts top-level category paths from the box-category
// left menu. Exported for the golden-fixture tests.
func ParseSections(doc *goquery.Document) []string {
	seen := make(map[string]bool)
	var sections []string
	doc.Find("ul.box-category > li > a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		u, err := url.Parse(href)
		if err != nil || u.Path == "" || u.Path == "/" {
			return
		}
		path := strings.TrimRight(u.Path, "/") + "/"
		if !seen[path] {
			seen[path] = true
			sections = append(sections, path)
		}
	})
	return sections
}

func (c *client) fetchSection(ctx context.Context, section string, seen map[string]bool, out *[]catalog.Product) error {
	section = "/" + strings.Trim(section, "/") + "/"

	doc, err := c.get(ctx, fmt.Sprintf("%s%s?limit=%d", c.baseURL, section, pageLimit))
	if err != nil {
		return err
	}
	items, maxPage := ParseListing(doc, c.baseURL)
	c.appendNew(items, seen, out)

	for page := 2; page <= maxPage; page++ {
		doc, err = c.get(ctx, fmt.Sprintf("%s%spage%d/?limit=%d", c.baseURL, section, page, pageLimit))
		if err != nil {
			return err
		}
		var mp int
		items, mp = ParseListing(doc, c.baseURL)
		if len(items) == 0 { // defensive: OpenCart clamped the page number
			break
		}
		if mp > maxPage {
			maxPage = mp
		}
		c.appendNew(items, seen, out)
	}
	log.Debug().Str("store", c.slug).Str("section", section).Int("pages", maxPage).Msg("section done")
	return nil
}

func (c *client) appendNew(items []catalog.Product, seen map[string]bool, out *[]catalog.Product) {
	for _, p := range items {
		// Categories overlap (a product listed under several menu
		// entries) — first occurrence wins, duplicates are skipped.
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
// listing page. Exported for the golden-fixture tests.
func ParseListing(doc *goquery.Document, baseURL string) (items []catalog.Product, maxPage int) {
	maxPage = 1
	// SEO pagination links: /<category>/pageN/ (optionally ?limit=...)
	doc.Find(`.pagination a[href]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if m := rePagePath.FindStringSubmatch(href); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > maxPage {
				maxPage = n
			}
		}
	})
	// cross-check with the results line: "... из 619 (страниц: 31)"
	if m := rePageCount.FindStringSubmatch(doc.Find(".pagination .results").Text()); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > maxPage {
			maxPage = n
		}
	}

	doc.Find(".product-list > div").Each(func(_ int, s *goquery.Selection) {
		title := s.Find(".name a").First()
		name := collapseSpaces(title.Text())
		href, _ := title.Attr("href")
		if name == "" || href == "" {
			return
		}

		p := catalog.Product{
			RawName:      name,
			URL:          absURL(baseURL, href),
			ExternalID:   externalID(href),
			CategoryPath: categoryPath(href),
			// listings render no stock state — a listed product is
			// treated as available (flooring is sold cut-to-order)
			InStock: true,
		}

		// OpenCart product_id from the hidden price input's data-item
		// (also the addToCart argument); fallback = URL slug.
		if id, ok := s.Find(".price input[data-item]").First().Attr("data-item"); ok && id != "" {
			p.ExternalID = id
		}

		// Price: the hidden input value is a clean number — item_special
		// (discount) wins over item_price; fallback = visible text, where
		// .price-new must beat the crossed-out .price-old.
		priceText := s.Find(".price").First().Text()
		if t := s.Find(".price .price-new").First().Text(); strings.TrimSpace(t) != "" {
			priceText = t
		}
		raw, ok := s.Find(`.price input[name="item_special"]`).First().Attr("value")
		if !ok {
			raw, ok = s.Find(`.price input[name="item_price"]`).First().Attr("value")
		}
		if !ok {
			raw = priceText
		}
		if v, pok := parsePrice(raw); pok {
			p.Price = &v
		}

		// sale unit from the visible price tail: "1 590.00 руб./м2" -> "м2"
		if m := reUnit.FindStringSubmatch(priceText); m != nil {
			p.Unit = m[1]
		}

		items = append(items, p)
	})
	return items, maxPage
}

// externalID fallback: last URL path segment without the .html suffix
// ("/laminat-taiga/.../laminat-taiga-dub-sayany.html" -> "laminat-taiga-dub-sayany").
func externalID(href string) string {
	segs := splitPath(href)
	if len(segs) == 0 {
		return ""
	}
	return strings.TrimSuffix(segs[len(segs)-1], ".html")
}

// categoryPath: category slug segments before the .html product file. The
// product URL carries its own (sub)category chain, which may differ from the
// menu section the card was found under.
func categoryPath(href string) string {
	segs := splitPath(href)
	if len(segs) < 2 {
		return ""
	}
	return strings.Join(segs[:len(segs)-1], " / ")
}

// splitPath returns the non-empty path segments of a relative or absolute URL.
func splitPath(href string) []string {
	u, err := url.Parse(href)
	if err != nil {
		return nil
	}
	var segs []string
	for _, s := range strings.Split(u.Path, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	return segs
}

func absURL(baseURL, href string) string {
	if strings.HasPrefix(href, "http") {
		return href
	}
	return baseURL + href
}

// parsePrice: "1590" (hidden input) / "1 590.00 руб./м2" / "1 130.00" -> float64.
func parsePrice(raw string) (float64, bool) {
	// cut currency tails ("руб./м2") before numeric cleanup
	raw = rePriceNum.FindString(raw)
	s := strings.Map(func(r rune) rune {
		switch r {
		case ' ', ' ', '\t', '\n':
			return -1
		case ',':
			return '.'
		}
		return r
	}, raw)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

var (
	// first number in the text: thousands separated by space/nbsp, decimal comma or dot
	rePriceNum = regexp.MustCompile(`\d[\d \x{00A0}]*(?:[.,]\d+)?`)
	// SEO pagination path segment: /laminat/page31/
	rePagePath = regexp.MustCompile(`/page(\d+)/`)
	// total page count in the results line: "(страниц: 31)"
	rePageCount = regexp.MustCompile(`страниц:\s*(\d+)`)
	// sale unit after the currency: "1 590.00 руб./м2" -> "м2"
	reUnit = regexp.MustCompile(`руб\.?\s*/\s*(\S+)`)
)

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
