// Package scraper implements the Scraper module (bounded context):
// orchestration of per-store catalog collection.
package scraper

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
	Run(params RunParams) (result []SourceResult, err error)
}

// SourceKind selects the client implementation for a source.
type SourceKind string

const (
	SourceMock       SourceKind = "mock"        // demo data, vertical slice
	SourceBitrixHTML SourceKind = "bitrix_html" // Bitrix server-rendered catalogs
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
}
