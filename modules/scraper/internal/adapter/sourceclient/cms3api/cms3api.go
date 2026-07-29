// Package cms3api scrapes Megagroup CMS.S3 storefronts («Сантехника &
// Отопление», sant-ot.ru): the catalog pages are rendered by Vue, but the
// data comes from a JSON action API on the very category URLs.
//
// Endpoints (recovered by probing the live site, 2026-07-29):
//
//	GET  /catalog                     — static (SEO) HTML with the full
//	     category menu: nested ul.catalog_list_2 of /catalog/<slug> links
//	POST /catalog/<slug...>           — body {"action":"init"} → JSON
//	     {"success":1,"perpage":"18","goods":[...]}
//
// The "init" action returns ALL goods of the category in one response —
// "perpage" is only a client-side display hint (verified live: 198 goods
// with perpage 18), so there is no server-side pagination to walk. A parent
// category returns the goods of all its descendants (verified live:
// /catalog/smesiteli ⊇ /catalog/smesiteli/dlya-vanny), which the crawl
// exploits: leaf categories go first so products keep the most specific
// category path, parents follow to sweep up goods missing from every leaf,
// duplicates are dropped by ExternalID.
//
// The listing carries no stock, quantity or unit data ("count" and
// "enabled" are constant 1 across the whole live catalog), so a listed
// good with a positive price is assumed sellable: InStock = price > 0.
// "price2" (the crossed-out pre-sale price slot in CMS.S3 templates) was
// empty on every live good and is ignored — the current price is "price".
//
// POLITENESS CONTRACT: robots.txt sets no Crawl-delay and disallows only
// GET query/pagination URLs (*page=*, /*?*) which this client never
// requests; it still sleeps `delay` (default 2s) before every request,
// browser User-Agent, one request at a time.
package cms3api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

const defaultDelay = 2 * time.Second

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
	// Sections are category URL paths to crawl ("/catalog/smesiteli");
	// empty = discover the whole menu from the /catalog page.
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

// category is one crawl target: a /catalog/<slug> URL plus the
// human-readable menu path ("Бытовая сантехника / Смесители").
type category struct {
	urlPath  string
	namePath string
	depth    int // menu nesting depth; deeper categories are crawled first
}

type goodsResponse struct {
	Success int       `json:"success"`
	Goods   []apiGood `json:"goods"`
}

// apiGood is one row of the "init" response. Only the fields the mapping
// needs; the API also ships photos, HTML body, timestamps etc.
type apiGood struct {
	GoodID  int64      `json:"good_id"`
	ID      flexString `json:"id"` // same value as good_id but string-encoded
	Title   string     `json:"title"`
	Price   flexString `json:"price"` // "2390.00"
	URL     string     `json:"url"`   // relative: /good/<slug>
	Enabled int        `json:"enabled"`
}

// flexString tolerates CMS.S3's loose typing: the same field arrives as
// "2037" or 2037 depending on the row (project_id is even null sometimes).
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	*f = flexString(strings.Trim(string(b), `"`))
	return nil
}

// FetchCatalog crawls every category with one "init" POST each. Any
// HTTP/decode error fails the WHOLE source: the scraper service then keeps
// yesterday's data, which beats silently swapping in a half-collected
// catalog.
func (c *client) FetchCatalog(ctx context.Context) ([]catalog.Product, error) {
	cats, err := c.categories(ctx)
	if err != nil {
		return nil, err
	}
	log.Info().Str("store", c.slug).Int("categories", len(cats)).Msg("discovered catalog categories")

	seen := make(map[string]bool)
	var out []catalog.Product
	for _, cat := range cats {
		var resp goodsResponse
		if err := c.postInit(ctx, c.baseURL+cat.urlPath, &resp); err != nil {
			return nil, fmt.Errorf("category %s: %w", cat.urlPath, err)
		}
		for _, g := range resp.Goods {
			p := c.mapGood(g, cat.namePath)
			if g.Enabled == 0 || p.ExternalID == "" || seen[p.ExternalID] {
				continue
			}
			seen[p.ExternalID] = true
			out = append(out, p)
		}
		log.Debug().Str("store", c.slug).Str("category", cat.namePath).Int("goods", len(resp.Goods)).Msg("category done")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("cms3api(%s): 0 products parsed — API probably changed", c.slug)
	}
	return out, nil
}

// categories returns the crawl plan: explicit Sections as-is, otherwise
// the menu of the /catalog page.
func (c *client) categories(ctx context.Context) ([]category, error) {
	if len(c.sections) > 0 {
		cats := make([]category, 0, len(c.sections))
		for _, s := range c.sections {
			p := "/" + strings.Trim(s, "/")
			cats = append(cats, category{urlPath: p, namePath: p[strings.LastIndex(p, "/")+1:]})
		}
		return cats, nil
	}
	return c.discoverCategories(ctx)
}

// discoverCategories parses the static category menu of the /catalog page.
// Deeper (more specific) categories are ordered first so that first-wins
// dedup keeps the most specific CategoryPath for each product.
func (c *client) discoverCategories(ctx context.Context) ([]category, error) {
	doc, err := c.getDoc(ctx, c.baseURL+"/catalog")
	if err != nil {
		return nil, fmt.Errorf("catalog menu: %w", err)
	}

	var cats []category
	index := make(map[string]int) // urlPath -> position in cats
	doc.Find(`a[href^="/catalog/"]`).Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		// robots.txt disallows query URLs; the menu also carries sort/filter
		// links which are not categories
		if strings.ContainsAny(href, "?#") {
			return
		}
		urlPath := "/" + strings.Trim(href, "/")
		name := collapseSpaces(a.Text())

		// menu path from the ancestor <li> chain, root first
		var names []string
		lis := a.ParentsFiltered("li")
		for i := lis.Length() - 1; i >= 1; i-- { // lis[0] is the anchor's own <li>
			if n := collapseSpaces(lis.Eq(i).ChildrenFiltered("a").First().Text()); n != "" {
				names = append(names, n)
			}
		}
		if name != "" {
			names = append(names, name)
		}

		if at, ok := index[urlPath]; ok {
			// icon-only duplicate anchors carry no text — keep whichever
			// occurrence has a name
			if cats[at].namePath == "" && len(names) > 0 {
				cats[at].namePath = strings.Join(names, " / ")
			}
			return
		}
		index[urlPath] = len(cats)
		cats = append(cats, category{
			urlPath:  urlPath,
			namePath: strings.Join(names, " / "),
			depth:    lis.Length(),
		})
	})
	if len(cats) == 0 {
		return nil, fmt.Errorf("cms3api(%s): no categories in /catalog menu — markup probably changed", c.slug)
	}
	sort.SliceStable(cats, func(i, j int) bool { return cats[i].depth > cats[j].depth })
	return cats, nil
}

func (c *client) mapGood(g apiGood, categoryPath string) catalog.Product {
	extID := string(g.ID)
	if g.GoodID > 0 { // good_id is the canonical numeric id
		extID = strconv.FormatInt(g.GoodID, 10)
	}
	p := catalog.Product{
		ExternalID:   extID,
		RawName:      collapseSpaces(g.Title),
		URL:          c.baseURL + g.URL,
		CategoryPath: categoryPath,
	}
	if v, ok := parsePrice(string(g.Price)); ok {
		p.Price = &v
		// The API exposes no stock data at all (see package comment): a
		// listed, enabled good with a price is assumed sellable.
		p.InStock = true
	}
	return p
}

// postInit POSTs {"action":"init"} to a category URL with one
// transient-error retry: a single failed request must not fail a polite
// multi-minute crawl of the whole source.
func (c *client) postInit(ctx context.Context, urlStr string, dst *goodsResponse) error {
	err := c.postInitOnce(ctx, urlStr, dst)
	if err != nil && ctx.Err() == nil {
		log.Warn().Str("url", urlStr).Err(err).Msg("retrying after fetch error")
		err = c.postInitOnce(ctx, urlStr, dst)
	}
	return err
}

func (c *client) postInitOnce(ctx context.Context, urlStr string, dst *goodsResponse) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, bytes.NewReader([]byte(`{"action":"init"}`)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.do(ctx, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("POST %s: decode: %w", urlStr, err)
	}
	if dst.Success != 1 {
		return fmt.Errorf("POST %s: success=%d — not a catalog category?", urlStr, dst.Success)
	}
	return nil
}

func (c *client) getDoc(ctx context.Context, urlStr string) (*goquery.Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(ctx, req)
	if err != nil && ctx.Err() == nil {
		// same one-retry policy as postInit
		log.Warn().Str("url", urlStr).Err(err).Msg("retrying after fetch error")
		req, _ = http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
		resp, err = c.do(ctx, req)
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return goquery.NewDocumentFromReader(resp.Body)
}

// do sends one polite request: pre-request sleep, browser UA.
func (c *client) do(ctx context.Context, req *http.Request) (*http.Response, error) {
	if c.slept { // no need to wait before the very first request
		if err := sleep(ctx, c.delay); err != nil {
			return nil, err
		}
	}
	c.slept = true

	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s %s: status %d", req.Method, req.URL, resp.StatusCode)
	}
	return resp, nil
}

// parsePrice: "2390.00" -> 2390; zero and unparsable values mean "no price".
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
