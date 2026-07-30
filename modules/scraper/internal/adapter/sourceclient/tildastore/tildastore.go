// Package tildastore scrapes Tilda Store storefronts («Космос», kosmos-ykt.ru,
// Yakutsk). The category grid is rendered by JavaScript (empty in the initial
// HTML), so there is no server-side listing to walk and no public catalog JSON.
// The reliable entry point is the store sitemap:
//
//	GET /sitemap-store.xml            — index of sitemap-store-partN.xml
//	GET /sitemap-store-partN.xml      — <loc> product URLs (…/tproduct/<lid>-<slug>)
//
// Each product page is server-rendered by Tilda Store and carries the name,
// price and SKU, so the crawl collects every product URL from the sitemap and
// then fetches the pages one by one. This is one request per product (the whole
// catalog), which is why the client is deliberately paced.
//
// Tilda exposes no stock or quantity, so a product with a positive price is
// assumed sellable (InStock = price > 0). The external id is the numeric Tilda
// product id (the "lid") taken from the URL, so no page fetch is needed to
// dedup.
//
// POLITENESS CONTRACT: robots.txt sets no Crawl-delay and does not disallow the
// /{category}/tproduct/ pages; the client still sleeps `delay` (default 700ms)
// before every request, browser User-Agent, one request at a time.
package tildastore

import (
	"context"
	"fmt"
	"io"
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

const (
	defaultDelay = 700 * time.Millisecond
	maxProducts  = 20000 // safety cap against a runaway sitemap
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

var (
	reLoc       = regexp.MustCompile(`(?s)<loc>\s*([^<]+?)\s*</loc>`)
	reProductID = regexp.MustCompile(`/tproduct/(\d+)-`)
)

// FetchCatalog collects every product URL from the store sitemap and parses
// each product page. Any HTTP/parse error fails the WHOLE source: the scraper
// service then keeps yesterday's data, which beats silently swapping in a
// half-collected catalog.
func (c *client) FetchCatalog(ctx context.Context) ([]catalog.Product, error) {
	urls, err := c.productURLs(ctx)
	if err != nil {
		return nil, err
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("tildastore(%s): no product URLs in sitemap — layout probably changed", c.slug)
	}
	log.Info().Str("store", c.slug).Int("urls", len(urls)).Msg("collected product URLs from sitemap")

	seen := make(map[string]bool)
	var out []catalog.Product
	for _, u := range urls {
		p, err := c.parseProduct(ctx, u)
		if err != nil {
			return nil, fmt.Errorf("product %s: %w", u, err)
		}
		if p.ExternalID == "" || seen[p.ExternalID] {
			continue
		}
		seen[p.ExternalID] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tildastore(%s): 0 products parsed — markup probably changed", c.slug)
	}
	log.Info().Str("store", c.slug).Int("products", len(out)).Msg("tildastore catalog fetched")
	return out, nil
}

// productURLs reads the sitemap index and every sub-sitemap it points to,
// returning the deduped list of /tproduct/ page URLs.
func (c *client) productURLs(ctx context.Context) ([]string, error) {
	index, err := c.getText(ctx, c.baseURL+"/sitemap-store.xml")
	if err != nil {
		return nil, fmt.Errorf("sitemap index: %w", err)
	}

	var parts, products []string
	for _, loc := range reLoc.FindAllStringSubmatch(index, -1) {
		u := loc[1]
		switch {
		case strings.Contains(u, "/tproduct/"):
			products = append(products, u) // flat sitemap (no index level)
		case strings.HasSuffix(u, ".xml"):
			parts = append(parts, u)
		}
	}

	seen := make(map[string]bool)
	for _, p := range products {
		seen[p] = true
	}
	for _, part := range parts {
		body, err := c.getText(ctx, part)
		if err != nil {
			return nil, fmt.Errorf("sitemap %s: %w", part, err)
		}
		for _, loc := range reLoc.FindAllStringSubmatch(body, -1) {
			u := loc[1]
			if strings.Contains(u, "/tproduct/") && !seen[u] {
				seen[u] = true
				products = append(products, u)
				if len(products) >= maxProducts {
					log.Warn().Str("store", c.slug).Int("cap", maxProducts).Msg("product URL cap hit — truncating")
					return products, nil
				}
			}
		}
	}
	return products, nil
}

func (c *client) parseProduct(ctx context.Context, urlStr string) (catalog.Product, error) {
	doc, err := c.getDoc(ctx, urlStr)
	if err != nil {
		return catalog.Product{}, err
	}
	p := catalog.Product{
		URL:          urlStr,
		ExternalID:   productID(urlStr),
		CategoryPath: categoryFromURL(urlStr),
	}

	name := strings.TrimSpace(doc.Find("h1.js-product-name").First().Text())
	if name == "" {
		name, _ = doc.Find(`meta[property="og:title"]`).First().Attr("content")
	}
	p.RawName = collapseSpaces(name)

	// Tilda renders the numeric price in a data attribute ("1112.0000").
	if raw, ok := doc.Find("[data-product-price-def]").First().Attr("data-product-price-def"); ok {
		if v, ok := parsePrice(raw); ok {
			p.Price = &v
			p.InStock = true // no stock signal on Tilda — a priced product is sellable
		}
	}
	return p, nil
}

// productID extracts the numeric Tilda "lid" from …/tproduct/<lid>-<slug>.
func productID(urlStr string) string {
	if m := reProductID.FindStringSubmatch(urlStr); m != nil {
		return m[1]
	}
	return ""
}

// categoryFromURL uses the path segment right before /tproduct/ as the category
// (Tilda product URLs are /{category}/tproduct/...); returns "" when the
// product sits at the site root with no category segment.
func categoryFromURL(urlStr string) string {
	u, err := url.Parse(urlStr)
	if err != nil {
		return ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, s := range segs {
		if s == "tproduct" && i > 0 {
			return segs[i-1]
		}
	}
	return ""
}

func (c *client) getDoc(ctx context.Context, urlStr string) (*goquery.Document, error) {
	body, err := c.get(ctx, urlStr)
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(strings.NewReader(body))
}

func (c *client) getText(ctx context.Context, urlStr string) (string, error) {
	return c.get(ctx, urlStr)
}

func (c *client) get(ctx context.Context, urlStr string) (string, error) {
	// one transient-error retry: a single slow page must not fail a long
	// polite crawl of the whole source
	body, err := c.getOnce(ctx, urlStr)
	if err != nil && ctx.Err() == nil {
		log.Warn().Str("url", urlStr).Err(err).Msg("retrying after fetch error")
		body, err = c.getOnce(ctx, urlStr)
	}
	return body, err
}

func (c *client) getOnce(ctx context.Context, urlStr string) (string, error) {
	if c.slept { // no need to wait before the very first request
		if err := sleep(ctx, c.delay); err != nil {
			return "", err
		}
	}
	c.slept = true

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: status %d", urlStr, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("GET %s: read: %w", urlStr, err)
	}
	return string(body), nil
}

// parsePrice: "1112.0000" -> 1112; zero and unparsable values mean "no price".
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
