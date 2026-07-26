// Package bitrixhtml scrapes Bitrix server-rendered catalogs (Металл Торг,
// Склад Ремонта, Сибирский Бизнес...). The Aspro-style markup is shared:
// .catalog_item cards, ?PAGEN_1=N pagination.
//
// POLITENESS CONTRACT: metalltorg.biz robots.txt allows everything but sets
// Crawl-delay: 3 — the client sleeps `delay` before every request. Browser
// User-Agent, one section at a time, no parallel fetching.
package bitrixhtml

import (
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

const defaultDelay = 3 * time.Second // metalltorg.biz robots.txt: Crawl-delay: 3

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
	// Sections are catalog section paths ("/catalog/krepezh/"). Empty slice =
	// discover top-level sections from /catalog/ automatically.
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
		http:     &http.Client{Timeout: 30 * time.Second},
		delay:    delay,
	}
}

func (c *client) StoreSlug() string { return c.slug }

// FetchCatalog walks every catalog section page by page. Any HTTP/parse error
// fails the WHOLE source: the scraper service then keeps yesterday's data,
// which beats silently swapping in a half-collected catalog.
func (c *client) FetchCatalog() ([]catalog.Product, error) {
	sections := c.sections
	if len(sections) == 0 {
		var err error
		if sections, err = c.discoverSections(); err != nil {
			return nil, fmt.Errorf("discover sections: %w", err)
		}
		log.Info().Str("store", c.slug).Int("sections", len(sections)).Msg("discovered catalog sections")
	}

	seen := make(map[string]bool)
	var out []catalog.Product
	for _, sec := range sections {
		if err := c.fetchSection(sec, seen, &out); err != nil {
			return nil, fmt.Errorf("section %s: %w", sec, err)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("bitrixhtml(%s): 0 products parsed — markup probably changed", c.slug)
	}
	return out, nil
}

// discoverSections collects top-level section links (/catalog/<one-segment>/)
// from the catalog root page.
func (c *client) discoverSections() ([]string, error) {
	doc, err := c.get(c.baseURL + "/catalog/")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var sections []string
	doc.Find(`a[href^="/catalog/"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		href = strings.SplitN(href, "?", 2)[0]
		if segs := splitPath(href); len(segs) == 2 && !seen[href] {
			seen[href] = true
			sections = append(sections, href)
		}
	})
	if len(sections) == 0 {
		return nil, fmt.Errorf("no sections found on /catalog/")
	}
	return sections, nil
}

func (c *client) fetchSection(section string, seen map[string]bool, out *[]catalog.Product) error {
	section = strings.TrimRight(section, "/") + "/"

	doc, err := c.get(c.baseURL + section)
	if err != nil {
		return err
	}
	items, maxPage := ParseListing(doc, c.baseURL)
	c.appendNew(items, seen, out)

	for page := 2; page <= maxPage; page++ {
		doc, err = c.get(fmt.Sprintf("%s%s?PAGEN_1=%d", c.baseURL, section, page))
		if err != nil {
			return err
		}
		items, _ = ParseListing(doc, c.baseURL)
		if len(items) == 0 { // defensive: Bitrix clamped the page number
			break
		}
		c.appendNew(items, seen, out)
	}
	log.Debug().Str("store", c.slug).Str("section", section).Int("pages", maxPage).Msg("section done")
	return nil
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

func (c *client) get(urlStr string) (*goquery.Document, error) {
	if c.slept { // no need to wait before the very first request
		time.Sleep(c.delay)
	}
	c.slept = true

	req, err := http.NewRequest(http.MethodGet, urlStr, nil)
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

// ParseListing extracts product cards and the max page number from one
// listing page. Exported for the golden-fixture tests.
func ParseListing(doc *goquery.Document, baseURL string) (items []catalog.Product, maxPage int) {
	maxPage = 1
	doc.Find(`a[href*="PAGEN_1="]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if u, err := url.Parse(href); err == nil {
			if n, err := strconv.Atoi(u.Query().Get("PAGEN_1")); err == nil && n > maxPage {
				maxPage = n
			}
		}
	})

	doc.Find(".catalog_item").Each(func(_ int, s *goquery.Selection) {
		title := s.Find(".item-title a").First()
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
			Unit:         strings.TrimPrefix(strings.TrimSpace(s.Find(".price_measure").First().Text()), "/"),
		}

		if v, ok := parsePrice(s.Find(".price_value").First().Text()); ok {
			p.Price = &v
		}

		stock := strings.ToLower(strings.TrimSpace(s.Find(".item-stock .value").First().Text()))
		p.InStock = stock != "" && !strings.Contains(stock, "нет") && !strings.Contains(stock, "под заказ")

		items = append(items, p)
	})
	return items, maxPage
}

// externalID: last path segment of the product URL — the numeric Bitrix
// element id ("/catalog/krepezh/samorezy/.../203190/" -> "203190").
func externalID(href string) string {
	segs := splitPath(href)
	if len(segs) == 0 {
		return ""
	}
	return segs[len(segs)-1]
}

// categoryPath: slug segments between /catalog/ and the element id.
func categoryPath(href string) string {
	segs := splitPath(href)
	if len(segs) < 3 {
		return ""
	}
	return strings.Join(segs[1:len(segs)-1], " / ")
}

func splitPath(href string) []string {
	href = strings.SplitN(href, "?", 2)[0]
	var segs []string
	for _, s := range strings.Split(href, "/") {
		if s != "" && !strings.HasPrefix(s, "http") && !strings.Contains(s, ".") {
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

// parsePrice: "1 048" / "1 048" (nbsp) / "983" / "2,90" -> float64.
func parsePrice(raw string) (float64, bool) {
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

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
