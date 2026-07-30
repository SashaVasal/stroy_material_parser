// Package its96api scrapes «Интехстрой» (its96.ru, Yakutsk). The storefront
// is a React SPA served from www.its96.ru; the catalog data comes from an open
// Django REST API on api.its96.ru:
//
//	GET /api/v1/landing/category/                                   — categories + subcategories
//	GET /api/v1/landing/category/<catUUID>/subcategory/<subUUID>/items/ — products of a subcategory
//	GET /api/v1/landing/category/<catUUID>/items/                   — ALL products of a category
//
// Product listings are flat JSON arrays with no pagination. A category's
// /items/ endpoint returns the goods of all its subcategories, so the crawl
// walks subcategories first (most specific CategoryPath wins) and then sweeps
// the category level for anything not filed under a subcategory; duplicates
// are dropped by UUID.
//
// The API carries no stock or quantity field, so a listed good with a positive
// price is assumed sellable (InStock = price > 0), like the CMS.S3 client.
//
// POLITENESS CONTRACT: robots.txt allows everything and sets no Crawl-delay;
// the client still sleeps `delay` (default 1s) before every request, browser
// User-Agent, one request at a time.
package its96api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

const defaultDelay = time.Second

// siteBase builds the user-facing product URL (SPA route /product/<uuid>),
// which lives on the www host, not the API host.
const siteBase = "https://www.its96.ru"

type client struct {
	slug    string
	baseURL string // API base, e.g. https://api.its96.ru
	http    *http.Client
	delay   time.Duration
	slept   bool
}

// Options tune the client per shop.
type Options struct {
	// Delay between HTTP requests; 0 = defaultDelay.
	Delay time.Duration
}

func New(slug, baseURL string, opts Options) ports.ISourceClient {
	delay := opts.Delay
	if delay <= 0 {
		delay = defaultDelay
	}
	return &client{
		slug:    slug,
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 60 * time.Second},
		delay:   delay,
	}
}

func (c *client) StoreSlug() string { return c.slug }

type apiCategory struct {
	UUID          string           `json:"uuid"`
	Name          string           `json:"name"`
	Subcategories []apiSubcategory `json:"subcategories"`
}

type apiSubcategory struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// apiItem is one product row. The API returns the price as a string ("378.00").
type apiItem struct {
	UUID              string   `json:"uuid"`
	Name              string   `json:"name"`
	Price             string   `json:"price"`
	UnitOfMeasurement string   `json:"unit_of_measurement"`
	Images            []string `json:"images"`
}

// FetchCatalog walks every category and subcategory. Any HTTP/decode error
// fails the WHOLE source: the scraper service then keeps yesterday's data,
// which beats silently swapping in a half-collected catalog.
func (c *client) FetchCatalog(ctx context.Context) ([]catalog.Product, error) {
	var cats []apiCategory
	if err := c.getJSON(ctx, c.baseURL+"/api/v1/landing/category/", &cats); err != nil {
		return nil, fmt.Errorf("category list: %w", err)
	}
	if len(cats) == 0 {
		return nil, fmt.Errorf("its96api(%s): empty category list — API probably changed", c.slug)
	}
	log.Info().Str("store", c.slug).Int("categories", len(cats)).Msg("discovered catalog categories")

	seen := make(map[string]bool)
	var out []catalog.Product
	for _, cat := range cats {
		// subcategories first — they give the most specific CategoryPath
		for _, sub := range cat.Subcategories {
			u := fmt.Sprintf("%s/api/v1/landing/category/%s/subcategory/%s/items/", c.baseURL, cat.UUID, sub.UUID)
			if err := c.appendItems(ctx, u, cat.Name+" / "+sub.Name, seen, &out); err != nil {
				return nil, fmt.Errorf("subcategory %s/%s: %w", cat.Name, sub.Name, err)
			}
		}
		// category-level sweep catches goods not filed under any subcategory;
		// goods already seen via a subcategory are skipped (first wins)
		u := fmt.Sprintf("%s/api/v1/landing/category/%s/items/", c.baseURL, cat.UUID)
		if err := c.appendItems(ctx, u, cat.Name, seen, &out); err != nil {
			return nil, fmt.Errorf("category %s: %w", cat.Name, err)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("its96api(%s): 0 products parsed — API probably changed", c.slug)
	}
	log.Info().Str("store", c.slug).Int("products", len(out)).Msg("its96 catalog fetched")
	return out, nil
}

func (c *client) appendItems(ctx context.Context, url, categoryPath string, seen map[string]bool, out *[]catalog.Product) error {
	var items []apiItem
	if err := c.getJSON(ctx, url, &items); err != nil {
		return err
	}
	for _, it := range items {
		if it.UUID == "" || seen[it.UUID] {
			continue
		}
		seen[it.UUID] = true
		*out = append(*out, mapItem(it, categoryPath))
	}
	return nil
}

func mapItem(it apiItem, categoryPath string) catalog.Product {
	p := catalog.Product{
		ExternalID:   it.UUID,
		RawName:      collapseSpaces(it.Name),
		Unit:         strings.TrimSpace(it.UnitOfMeasurement),
		URL:          siteBase + "/product/" + it.UUID,
		CategoryPath: categoryPath,
	}
	// The API exposes no stock field: a listed good with a price is sellable.
	if v, ok := parsePrice(it.Price); ok {
		p.Price = &v
		p.InStock = true
	}
	return p
}

func (c *client) getJSON(ctx context.Context, urlStr string, dst any) error {
	// one transient-error retry: a single failed request must not fail a
	// polite crawl of the whole source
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

// parsePrice: "378.00" -> 378; zero and unparsable values mean "no price".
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
