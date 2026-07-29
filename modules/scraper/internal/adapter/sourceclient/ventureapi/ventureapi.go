// Package ventureapi scrapes ГК «Венчур» shops (planeta-electro.com — shop
// "pe", unicom-ykt.ru — shop "uc"): Nuxt storefronts over a shared JSON API.
// The two sites serve the SAME catalog and prices from one backend; only the
// shop code in the query differs.
//
// Endpoints (recovered from the sites' own frontend bundles, 2026-07-28):
//
//	GET /api/catalog/all                        — full section tree
//	GET /api/catalog/uuid/<uuid>/products       — paged section listing;
//	    query: limit (1..100), page, sort (int), shop
//
// The listing already carries price, sale price, unit and exact stock
// quantity, so no per-product requests are needed.
//
// POLITENESS CONTRACT: robots.txt sets no Crawl-delay; the client still
// sleeps `delay` (default 1s) before every request, browser User-Agent,
// one request at a time.
package ventureapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

const (
	defaultDelay = time.Second
	pageLimit    = 100 // API validation caps limit at 100
)

type client struct {
	slug    string
	baseURL string
	shop    string
	http    *http.Client
	delay   time.Duration
	slept   bool
}

// Options tune the client per shop.
type Options struct {
	// Delay between HTTP requests; 0 = defaultDelay.
	Delay time.Duration
}

func New(slug, baseURL, shop string, opts Options) ports.ISourceClient {
	delay := opts.Delay
	if delay <= 0 {
		delay = defaultDelay
	}
	return &client{
		slug:    slug,
		baseURL: strings.TrimRight(baseURL, "/"),
		shop:    shop,
		http:    &http.Client{Timeout: 60 * time.Second},
		delay:   delay,
	}
}

func (c *client) StoreSlug() string { return c.slug }

// treeNode is one section of /api/catalog/all. Leaves carry no "childs".
type treeNode struct {
	ID     int                  `json:"id"`
	UUID   string               `json:"uuid"`
	Name   string               `json:"name"`
	Childs map[string]*treeNode `json:"childs"`
}

// section is a leaf of the catalog tree: the only level whose listing does
// not duplicate its descendants.
type section struct {
	uuid string
	path string // human-readable names: "Инженерные системы / Водонагреватели"
}

type productsPage struct {
	Products      []apiProduct `json:"products"`
	Pages         flexInt      `json:"pages"`
	ProductsCount flexInt      `json:"productsCount"`
}

// flexInt tolerates the API's inconsistent number encoding: most sections
// return `"pages": 2`, some return `"pages": "2"`.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*f = flexInt(v)
	return nil
}

// apiProduct is one listing row. The API returns all numbers as strings.
type apiProduct struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	NameEn     string `json:"name_en"`
	Price      string `json:"price"`
	OfferPrice string `json:"offer_price"`
	PriceUnit  string `json:"price_unit"`
	Quantity   string `json:"quantity"`
}

// FetchCatalog walks every leaf section page by page. Any HTTP/decode error
// fails the WHOLE source: the scraper service then keeps yesterday's data,
// which beats silently swapping in a half-collected catalog.
func (c *client) FetchCatalog(ctx context.Context) ([]catalog.Product, error) {
	var tree map[string]*treeNode
	if err := c.getJSON(ctx, c.baseURL+"/api/catalog/all", &tree); err != nil {
		return nil, fmt.Errorf("catalog tree: %w", err)
	}
	sections := leaves(tree, "")
	if len(sections) == 0 {
		return nil, fmt.Errorf("ventureapi(%s): empty catalog tree — API probably changed", c.slug)
	}
	log.Info().Str("store", c.slug).Int("sections", len(sections)).Msg("discovered catalog sections")

	seen := make(map[string]bool)
	var out []catalog.Product
	for _, sec := range sections {
		if err := c.fetchSection(ctx, sec, seen, &out); err != nil {
			return nil, fmt.Errorf("section %s: %w", sec.path, err)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ventureapi(%s): 0 products parsed — API probably changed", c.slug)
	}
	return out, nil
}

// leaves flattens the section tree into leaf sections with name paths,
// ordered by section id for a deterministic crawl.
func leaves(nodes map[string]*treeNode, prefix string) []section {
	ordered := make([]*treeNode, 0, len(nodes))
	for _, n := range nodes {
		ordered = append(ordered, n)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })

	var out []section
	for _, n := range ordered {
		path := n.Name
		if prefix != "" {
			path = prefix + " / " + n.Name
		}
		if len(n.Childs) == 0 {
			out = append(out, section{uuid: n.UUID, path: path})
			continue
		}
		out = append(out, leaves(n.Childs, path)...)
	}
	return out
}

func (c *client) fetchSection(ctx context.Context, sec section, seen map[string]bool, out *[]catalog.Product) error {
	pages := 1
	for page := 1; page <= pages; page++ {
		q := url.Values{
			"limit": {strconv.Itoa(pageLimit)},
			"page":  {strconv.Itoa(page)},
			"sort":  {"1"},
			"shop":  {c.shop},
		}
		var resp productsPage
		u := fmt.Sprintf("%s/api/catalog/uuid/%s/products?%s", c.baseURL, sec.uuid, q.Encode())
		if err := c.getJSON(ctx, u, &resp); err != nil {
			return err
		}
		if int(resp.Pages) > pages {
			pages = int(resp.Pages)
		}
		if len(resp.Products) == 0 { // defensive: fewer pages than promised
			break
		}
		for _, ap := range resp.Products {
			p := c.mapProduct(ap, sec.path)
			// A product may be listed in several sections — first
			// occurrence wins, duplicates by ExternalID are skipped.
			if p.ExternalID == "" || seen[p.ExternalID] {
				continue
			}
			seen[p.ExternalID] = true
			*out = append(*out, p)
		}
	}
	log.Debug().Str("store", c.slug).Str("section", sec.path).Int("pages", pages).Msg("section done")
	return nil
}

func (c *client) mapProduct(ap apiProduct, categoryPath string) catalog.Product {
	p := catalog.Product{
		ExternalID:   ap.ID,
		RawName:      collapseSpaces(ap.Name),
		Unit:         ap.PriceUnit,
		URL:          fmt.Sprintf("%s/product/%s-%s", c.baseURL, ap.NameEn, ap.ID),
		CategoryPath: categoryPath,
	}
	// sale positions carry the discounted price in offer_price while the
	// plain price keeps the pre-sale value
	if v, ok := parsePrice(ap.OfferPrice); ok {
		p.Price = &v
	} else if v, ok := parsePrice(ap.Price); ok {
		p.Price = &v
	}
	// quantity ("148.000") is the sum over the shop's city warehouses
	if qf, err := strconv.ParseFloat(ap.Quantity, 64); err == nil {
		n := int(qf)
		p.Quantity = &n
		p.InStock = qf > 0
	}
	return p
}

func (c *client) getJSON(ctx context.Context, urlStr string, dst any) error {
	// one transient-error retry: a single failed request must not fail a
	// multi-hour polite crawl of the whole source
	err := c.getJSONOnce(ctx, urlStr, dst)
	if err != nil && ctx.Err() == nil {
		log.Warn().Str("url", urlStr).Err(err).Msg("retrying after fetch error")
		err = c.getJSONOnce(ctx, urlStr, dst)
	}
	return err
}

func (c *client) getJSONOnce(ctx context.Context, urlStr string, dst any) error {
	if c.slept { // no need to wait before the very first request
		if err := sleep(ctx, c.delay); err != nil {
			return err
		}
	}
	c.slept = true

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", urlStr, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("GET %s: decode: %w", urlStr, err)
	}
	return nil
}

// parsePrice: "6740.00" -> 6740; zero and unparsable values mean "no price".
func parsePrice(raw string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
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
