// Package bitrixhtml scrapes Bitrix server-rendered catalogs (Металл Торг,
// Склад Ремонта...). The crawl mechanics are shared — /catalog/<section>/
// walking and ?PAGEN_1=N pagination — while card markup differs per shop
// template and is described by a Profile.
//
// POLITENESS CONTRACT: metalltorg.biz robots.txt allows everything but sets
// Crawl-delay: 3 — the client sleeps `delay` before every request. Browser
// User-Agent, one section at a time, no parallel fetching.
package bitrixhtml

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

const defaultDelay = 3 * time.Second // metalltorg.biz robots.txt: Crawl-delay: 3

// Profile describes one shop template's card markup. All selectors are
// goquery CSS selectors evaluated inside the Card element.
type Profile struct {
	Card  string // product card container
	Title string // <a> with the product name and URL
	// PriceNew is tried before Price — templates with discounts render
	// both old and new prices, and the plain Price selector would pick
	// the crossed-out one first. Empty = only Price is used.
	PriceNew string
	Price    string
	Unit     string // sale unit element ("/уп."); empty = unit unknown
	Stock    string // textual stock label; empty = assume in stock
	// QuantityPlus is the stepper plus-button carrying data-max = exact
	// stock amount; empty = quantity unknown.
	QuantityPlus string
	// ExternalIDAttr names a card attribute holding the Bitrix element id
	// ("data-id"). Empty = last URL path segment.
	ExternalIDAttr string
}

// ProfileAspro — Aspro Next template (metalltorg.biz).
var ProfileAspro = Profile{
	Card:         ".catalog_item",
	Title:        ".item-title a",
	Price:        ".price_value",
	Unit:         ".price_measure",
	Stock:        ".item-stock .value",
	QuantityPlus: ".counter_block .plus[data-max]",
}

// ProfileCapitalim — «capitalim» template (yakutia.skladremonta.ru).
// Cards carry no unit and no stepper; availability is a delivery-date
// line ("Доставим 14 августа") that reads as in-stock unless negative.
var ProfileCapitalim = Profile{
	Card:           ".product-list-item",
	Title:          ".product-list-item__name-link",
	PriceNew:       ".product-list-item__price--new",
	Price:          ".product-list-item__price",
	Stock:          ".product-list-item__available-status",
	ExternalIDAttr: "data-id",
}

// ProfileAsproPremier — Aspro Premier template (sibnord.ru). The visible price
// sits in .price__new-val as text ("24 ₽"); availability is schema.org
// microdata (attribute-only, no text label) so stock is left to the stepper's
// data-max. Product URLs are slug-based, so the external id defaults to the
// URL's last path segment (no clean data-id on the card container).
var ProfileAsproPremier = Profile{
	Card:         ".catalog-block__item",
	Title:        ".catalog-block__info-title a",
	Price:        ".price__new-val",
	QuantityPlus: `[data-action="basket"]`,
}

// Profiles maps SourceConfig.Template names to markup profiles.
var Profiles = map[string]Profile{
	"":              ProfileAspro, // default
	"aspro":         ProfileAspro,
	"capitalim":     ProfileCapitalim,
	"aspro_premier": ProfileAsproPremier,
}

type client struct {
	slug     string
	baseURL  string
	sections []string
	profile  Profile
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
	// Profile selects the card markup; zero value = ProfileAspro.
	Profile Profile
}

func New(slug, baseURL string, opts Options) ports.ISourceClient {
	delay := opts.Delay
	if delay <= 0 {
		delay = defaultDelay
	}
	profile := opts.Profile
	if profile.Card == "" {
		profile = ProfileAspro
	}
	return &client{
		slug:     slug,
		baseURL:  strings.TrimRight(baseURL, "/"),
		sections: opts.Sections,
		profile:  profile,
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
		if err := c.fetchSection(ctx, sec, seen, visited, &out); err != nil {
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
func (c *client) discoverSections(ctx context.Context) ([]string, error) {
	doc, err := c.get(ctx, c.baseURL+"/catalog/")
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

// maxSectionSegs bounds subsection descent: "catalog/a/b/c" = 4 path segments.
const maxSectionSegs = 5

func (c *client) fetchSection(ctx context.Context, section string, seen, visited map[string]bool, out *[]catalog.Product) error {
	section = strings.TrimRight(section, "/") + "/"
	if visited[section] {
		return nil
	}
	visited[section] = true

	doc, err := c.get(ctx, c.baseURL+section)
	if err != nil {
		return err
	}
	items, maxPage := ParseListing(doc, c.baseURL, c.profile)
	c.appendNew(items, seen, out)

	if len(items) == 0 {
		// a section index without product cards (Склад Ремонта renders
		// subsection tiles at the top level) — descend one level down
		for _, sub := range c.subsections(doc, section) {
			if err := c.fetchSection(ctx, sub, seen, visited, out); err != nil {
				return err
			}
		}
		return nil
	}

	// maxPage comes from the FIRST page's pager, which on a "windowed" pager
	// (…1 2 3 … 8) points at the last VISIBLE page, not the real last one.
	// Re-read it from every page so the tail of a long section isn't lost.
	for page := 2; page <= maxPage; page++ {
		doc, err = c.get(ctx, fmt.Sprintf("%s%s?PAGEN_1=%d", c.baseURL, section, page))
		if err != nil {
			return err
		}
		var mp int
		items, mp = ParseListing(doc, c.baseURL, c.profile)
		if len(items) == 0 { // defensive: Bitrix clamped the page number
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

// subsections collects links one path level below the given section from a
// card-less section index page. Bitrix filter pseudo-paths are skipped.
func (c *client) subsections(doc *goquery.Document, section string) []string {
	want := len(splitPath(section)) + 1
	if want > maxSectionSegs {
		return nil
	}
	dedup := map[string]bool{}
	var subs []string
	doc.Find(`a[href^="` + section + `"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		href = strings.SplitN(href, "?", 2)[0]
		if strings.Contains(href, "/filter/") {
			return
		}
		if segs := splitPath(href); len(segs) == want && !dedup[href] {
			dedup[href] = true
			subs = append(subs, href)
		}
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
// listing page. Exported for the golden-fixture tests.
func ParseListing(doc *goquery.Document, baseURL string, profile Profile) (items []catalog.Product, maxPage int) {
	maxPage = 1
	doc.Find(`a[href*="PAGEN_1="]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if u, err := url.Parse(href); err == nil {
			if n, err := strconv.Atoi(u.Query().Get("PAGEN_1")); err == nil && n > maxPage {
				maxPage = n
			}
		}
	})

	doc.Find(profile.Card).Each(func(_ int, s *goquery.Selection) {
		title := s.Find(profile.Title).First()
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
		}
		if profile.ExternalIDAttr != "" {
			if id, ok := s.Attr(profile.ExternalIDAttr); ok && id != "" {
				p.ExternalID = id
			}
		}
		if profile.Unit != "" {
			p.Unit = strings.TrimPrefix(strings.TrimSpace(s.Find(profile.Unit).First().Text()), "/")
		}

		priceText := ""
		if profile.PriceNew != "" {
			priceText = s.Find(profile.PriceNew).First().Text()
		}
		if strings.TrimSpace(priceText) == "" {
			priceText = s.Find(profile.Price).First().Text()
		}
		if v, ok := parsePrice(priceText); ok {
			p.Price = &v
		}

		if profile.Stock != "" {
			stock := strings.ToLower(strings.TrimSpace(s.Find(profile.Stock).First().Text()))
			p.InStock = stock != "" && !strings.Contains(stock, "нет") && !strings.Contains(stock, "под заказ")
		} else {
			p.InStock = true
		}

		// exact stock amount: the quantity stepper's plus-button carries
		// data-max = available quantity; absent for out-of-stock items
		if profile.QuantityPlus != "" {
			if raw, ok := s.Find(profile.QuantityPlus).First().Attr("data-max"); ok {
				if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && n >= 0 {
					p.Quantity = &n
				}
			}
		}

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
	// cut currency tails ("898 руб.") before numeric cleanup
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

// first number in the text: thousands separated by space/nbsp, decimal comma or dot
var rePriceNum = regexp.MustCompile(`\d[\d \x{00A0}]*(?:[.,]\d+)?`)

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
