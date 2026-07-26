// Package bitrixhtml scrapes Bitrix server-rendered catalogs (Металл Торг,
// Склад Ремонта, Сибирский Бизнес...). Selectors differ slightly per shop —
// pass them via New once verified in the browser.
//
// POLITENESS CONTRACT: <=1 request/sec, browser-like User-Agent, respect
// robots.txt. Prefer sitemap.xml / YML feeds over crawling when available.
package bitrixhtml

import (
	"fmt"
	"net/http"
	"time"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

type client struct {
	slug    string
	baseURL string
	http    *http.Client
	delay   time.Duration
}

func New(slug, baseURL string) ports.ISourceClient {
	return &client{
		slug:    slug,
		baseURL: baseURL,
		http:    &http.Client{Timeout: 30 * time.Second},
		delay:   1500 * time.Millisecond,
	}
}

func (c *client) StoreSlug() string { return c.slug }

// FetchCatalog: walk category pages (or sitemap.xml), parse product cards
// with goquery, paginate via ?PAGEN_1=N. Selectors are shop-specific —
// fill them in after checking the real markup locally:
//
//	doc.Find(".catalog_item").Each(func(_ int, s *goquery.Selection) {
//	    name  := s.Find(".item-title").Text()
//	    price := s.Find(".price_value").Text()
//	    ...
//	})
func (c *client) FetchCatalog() ([]catalog.Product, error) {
	return nil, fmt.Errorf("bitrixhtml(%s): selectors not configured yet — verify markup of %s locally and implement", c.slug, c.baseURL)
}
