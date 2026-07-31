// Package catalog implements the Catalog module (bounded context):
// stores, products, name normalization and cross-store search.
package catalog

import (
	"context"
	"time"
)

// Store is a data source — a shop whose catalog we aggregate.
type Store struct {
	ID                string     `json:"id"`
	Slug              string     `json:"slug"`
	Name              string     `json:"name"`
	SiteURL           string     `json:"siteUrl"`
	Phone             string     `json:"phone"`
	Address           string     `json:"address"`
	Hours             string     `json:"hours"`
	PricesApproximate bool       `json:"pricesApproximate"`
	ScrapedAt         *time.Time `json:"scrapedAt"`
	ScrapeOK          bool       `json:"scrapeOk"`
	ProductCount      int        `json:"productCount"`
}

// Product is a single store position (one row of a store's catalog).
type Product struct {
	ID         string         `json:"id"`
	StoreID    string         `json:"storeId"`
	ExternalID string         `json:"externalId"`
	RawName    string         `json:"rawName"`
	NormName   string         `json:"normName"`
	Attrs      map[string]any `json:"attrs"`
	Price      *float64       `json:"price"`
	Unit       string         `json:"unit"`
	InStock    bool           `json:"inStock"`
	// Quantity is the exact stock amount when the source exposes it
	// (bitrix quantity stepper data-max); nil = unknown, only the
	// textual in-stock label is available.
	Quantity     *int      `json:"quantity"`
	URL          string    `json:"url"`
	CategoryPath string    `json:"categoryPath"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// SearchItem is a search hit: a product together with its store info.
type SearchItem struct {
	Product
	StoreName string `json:"storeName"`
	StoreSlug string `json:"storeSlug"`
}

// Sort options for search results.
const (
	SortRelevance = "relevance"
	SortPriceAsc  = "price_asc"
	SortPriceDesc = "price_desc"
)

// SearchParams — cursor pagination + filters. The cursor is opaque to callers.
type SearchParams struct {
	Query       string   `json:"query"`
	InStockOnly bool     `json:"inStockOnly"`
	StoreSlugs  []string `json:"storeSlugs"`
	Sort        string   `json:"sort"`
	Cursor      string   `json:"cursor"`
	Limit       int      `json:"limit"`
}

// ClickParams describes one result-click event for analytics: which product of
// which store a user opened, and the search query that surfaced it.
type ClickParams struct {
	Query       string `json:"query"`
	StoreSlug   string `json:"storeSlug"`
	ProductName string `json:"productName"`
	URL         string `json:"url"`
}

// ICatalogService is the module's public API. Other modules depend on this
// interface (through their own narrow ports), never on the implementation.
type ICatalogService interface {
	SearchProducts(params SearchParams) (result []SearchItem, nextCursor string, err error)
	ListStores() (result []Store, err error)
	// ReplaceStoreCatalog atomically replaces all products of a store
	// (normalizing names and extracting attributes) and returns the new count.
	ReplaceStoreCatalog(ctx context.Context, storeSlug string, products []Product) (count int, err error)
	// StoreProductCount returns the store's current product count (used by the
	// scraper for its ±30% catalog-drift alert).
	StoreProductCount(ctx context.Context, storeSlug string) (count int, err error)
	// MarkScrapeFailed flags the store's latest scrape as failed.
	MarkScrapeFailed(ctx context.Context, storeSlug string) (err error)
	LogSearch(query string, results int) (err error)
	// LogClick records that a user opened a product from the results.
	LogClick(params ClickParams) (err error)
}
