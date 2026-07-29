// Package woostore scrapes WordPress/WooCommerce shops through the public
// Store API (stroysiti-ykt.ru — «Строй Сити», Yakutsk).
//
// Endpoint (verified live 2026-07-29):
//
//	GET /wp-json/wc/store/v1/products?per_page=100&page=N
//
// No auth needed; the total page count comes in the X-WP-TotalPages response
// header. The listing already carries the final price, stock flag and (for
// low-stock positions) the exact remaining quantity, so no per-product
// requests are needed.
//
// POLITENESS CONTRACT: robots.txt does not restrict /wp-json and sets no
// Crawl-delay; the client still sleeps `delay` (default 1s) before every
// request, browser User-Agent, one request at a time.
package woostore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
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
	pageLimit    = 100   // Store API caps per_page at 100
	maxPages     = 10000 // safety valve against an API that never signals the end
)

type client struct {
	slug    string
	baseURL string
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

// apiProduct is one listing row of /wp-json/wc/store/v1/products. Unlike the
// venture API, ids are real JSON numbers here; only prices are strings.
type apiProduct struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Permalink string    `json:"permalink"`
	Prices    apiPrices `json:"prices"`
	IsInStock bool      `json:"is_in_stock"`
	// LowStockRemaining is non-null only when stock is at or below the
	// shop's low-stock threshold; null = in stock but amount unknown.
	LowStockRemaining *int          `json:"low_stock_remaining"`
	Categories        []apiCategory `json:"categories"`
}

// apiPrices carries money as strings in MINOR currency units: with
// currency_minor_unit=2 the string "123456" means 1234.56, with 0 — 123456.
// stroysiti-ykt.ru runs minor_unit=0, but the divisor is computed from the
// response so a WooCommerce shop with kopecks keeps working.
type apiPrices struct {
	// Price is the FINAL price: for sale positions WooCommerce puts the
	// discounted value here while regular_price keeps the pre-sale one
	// (verified on live data: price=450, regular_price=500, sale_price=450).
	Price             string `json:"price"`
	RegularPrice      string `json:"regular_price"`
	SalePrice         string `json:"sale_price"`
	CurrencyMinorUnit int    `json:"currency_minor_unit"`
}

type apiCategory struct {
	Name string `json:"name"`
}

// FetchCatalog walks the flat product listing page by page. Any HTTP/decode
// error fails the WHOLE source: the scraper service then keeps yesterday's
// data, which beats silently swapping in a half-collected catalog.
//
// Termination does NOT rely solely on X-WP-TotalPages: when that header is
// missing or garbled (totalPages==0) the crawl keeps going until it sees a
// short page (fewer than pageLimit items), the real end-of-listing signal.
// Otherwise a missing header would truncate the catalog after page 1 and the
// swap would silently replace a full catalog with 100 products.
func (c *client) FetchCatalog(ctx context.Context) ([]catalog.Product, error) {
	seen := make(map[string]bool)
	var out []catalog.Product
	lastPage := 0
	for page := 1; page <= maxPages; page++ {
		u := fmt.Sprintf("%s/wp-json/wc/store/v1/products?per_page=%d&page=%d", c.baseURL, pageLimit, page)
		items, totalPages, err := c.getPage(ctx, u)
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", page, err)
		}
		if len(items) == 0 {
			break
		}
		lastPage = page
		for _, ap := range items {
			p := mapProduct(ap)
			// The flat listing should not repeat ids, but dedup anyway —
			// first occurrence wins.
			if p.ExternalID == "" || seen[p.ExternalID] {
				continue
			}
			seen[p.ExternalID] = true
			out = append(out, p)
		}
		if totalPages > 0 {
			if page >= totalPages {
				break // header is present and trustworthy
			}
			continue // trust the header even if this page came back short
		}
		if len(items) < pageLimit {
			break // no header to trust — a short page is the end of the listing
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("woostore(%s): 0 products parsed — API probably changed", c.slug)
	}
	log.Info().Str("store", c.slug).Int("pages", lastPage).Int("products", len(out)).Msg("woostore catalog fetched")
	return out, nil
}

func mapProduct(ap apiProduct) catalog.Product {
	p := catalog.Product{
		RawName:      collapseSpaces(ap.Name),
		URL:          ap.Permalink,
		InStock:      ap.IsInStock,
		CategoryPath: categoryPath(ap.Categories),
	}
	if ap.ID != 0 {
		p.ExternalID = strconv.FormatInt(ap.ID, 10)
	}
	if v, ok := parseMinorPrice(ap.Prices.Price, ap.Prices.CurrencyMinorUnit); ok {
		p.Price = &v
	}
	if ap.LowStockRemaining != nil {
		n := *ap.LowStockRemaining
		p.Quantity = &n
	}
	return p
}

func categoryPath(cats []apiCategory) string {
	names := make([]string, 0, len(cats))
	for _, c := range cats {
		if c.Name != "" {
			names = append(names, collapseSpaces(c.Name))
		}
	}
	return strings.Join(names, " / ")
}

// parsePage decodes one Store API listing page (a bare JSON array).
func parsePage(r io.Reader) ([]apiProduct, error) {
	var items []apiProduct
	if err := json.NewDecoder(r).Decode(&items); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	return items, nil
}

func (c *client) getPage(ctx context.Context, urlStr string) ([]apiProduct, int, error) {
	// one transient-error retry: a single failed request must not fail a
	// long polite crawl of the whole source
	items, pages, err := c.getPageOnce(ctx, urlStr)
	if err != nil && ctx.Err() == nil {
		log.Warn().Str("url", urlStr).Err(err).Msg("retrying after fetch error")
		items, pages, err = c.getPageOnce(ctx, urlStr)
	}
	return items, pages, err
}

func (c *client) getPageOnce(ctx context.Context, urlStr string) ([]apiProduct, int, error) {
	if c.slept { // no need to wait before the very first request
		if err := sleep(ctx, c.delay); err != nil {
			return nil, 0, err
		}
	}
	c.slept = true

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("GET %s: status %d", urlStr, resp.StatusCode)
	}
	// missing/garbled header -> 0, the page loop then stops on an empty page
	totalPages, _ := strconv.Atoi(resp.Header.Get("X-WP-TotalPages"))
	items, err := parsePage(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("GET %s: %w", urlStr, err)
	}
	return items, totalPages, nil
}

// parseMinorPrice converts a minor-unit price string to major units:
// ("450", 0) -> 450; ("123456", 2) -> 1234.56. Zero and unparsable values
// mean "no price".
func parseMinorPrice(raw string, minorUnit int) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	if minorUnit > 0 {
		v /= math.Pow10(minorUnit)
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
