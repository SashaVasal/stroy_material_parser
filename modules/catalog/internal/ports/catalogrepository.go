// Package ports defines interfaces (ports) the hexagon core depends on.
package ports

import "github.com/SashaVasal/stroy_material_parser/modules/catalog"

// ICatalogRepository is an outbound port to persistence. The domain doesn't
// know or care whether the implementation is PostgreSQL or in-memory.
type ICatalogRepository interface {
	SearchProducts(params catalog.SearchParams) (result []catalog.SearchItem, nextCursor string, err error)
	ListStores() (result []catalog.Store, err error)
	// ReplaceStoreCatalog deletes the store's products and inserts the new set
	// in a single transaction, updating the store's scraped_at/scrape_ok.
	ReplaceStoreCatalog(storeSlug string, products []catalog.Product) (count int, err error)
	InsertSearchLog(query string, results int) (err error)
}
