// Package scraper implements the Scraper module (bounded context):
// orchestration of per-store catalog collection.
package scraper

import "context"

// SourceResult describes the outcome of scraping one source.
type SourceResult struct {
	StoreSlug string `json:"storeSlug"`
	Count     int    `json:"count"`
	DryRun    bool   `json:"dryRun"`
	Err       string `json:"err,omitempty"`
}

// RunParams controls a scraping run.
type RunParams struct {
	StoreSlug string // empty = all configured sources
	DryRun    bool
}

// IScraperService is the module's public API.
type IScraperService interface {
	Run(ctx context.Context, params RunParams) (result []SourceResult, err error)
}

// SourceKind selects the client implementation for a source.
type SourceKind string

const (
	SourceMock         SourceKind = "mock"          // demo data, vertical slice
	SourceBitrixHTML   SourceKind = "bitrix_html"   // Bitrix server-rendered catalogs
	SourceVentureAPI   SourceKind = "venture_api"   // ГК «Венчур» Nuxt storefronts (JSON API)
	SourceWooStore     SourceKind = "woo_store"     // WooCommerce Store API (JSON)
	SourceUniSiter     SourceKind = "unisiter"      // uniSiter server-rendered catalogs
	SourceOpenCartHTML SourceKind = "opencart_html" // OpenCart server-rendered catalogs
	SourceCMS3API      SourceKind = "cms3_api"      // Megagroup CMS.S3 Vue storefronts (JSON API)
	SourceIts96API     SourceKind = "its96_api"     // Интехстрой — React SPA + Django REST API
	SourceTildaStore   SourceKind = "tilda_store"   // Tilda Store storefronts (sitemap + product pages)
)

// SourceConfig declaratively describes one source; the factory maps it to a
// concrete ISourceClient. cmd/ never touches internal adapters directly.
type SourceConfig struct {
	Slug    string
	Kind    SourceKind
	BaseURL string
	// Sections: catalog section paths to crawl (bitrix_html). Empty =
	// auto-discover top-level sections from /catalog/.
	Sections []string
	// Template names the markup profile for bitrix_html sources
	// ("aspro" — default, "capitalim"). Bitrix shops share the crawl
	// mechanics (sections, ?PAGEN_1=) but differ in card CSS.
	Template string
	// Shop is the venture_api shop code sent in every API query
	// ("pe" — planeta-electro.com, "uc" — unicom-ykt.ru).
	Shop string
}
