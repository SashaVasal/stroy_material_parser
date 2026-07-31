// Package ports defines interfaces (ports) the hexagon core depends on.
package ports

import (
	"context"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
)

// ICatalogRepository is an outbound port to persistence. The domain doesn't
// know or care whether the implementation is PostgreSQL or in-memory.
type ICatalogRepository interface {
	SearchProducts(params catalog.SearchParams) (result []catalog.SearchItem, nextCursor string, err error)
	ListStores() (result []catalog.Store, err error)
	// ReplaceStoreCatalog deletes the store's products and inserts the new set
	// in a single transaction, updating the store's scraped_at/scrape_ok.
	// A per-store advisory lock serializes concurrent replaces of one store.
	ReplaceStoreCatalog(ctx context.Context, storeSlug string, products []catalog.Product) (count int, err error)
	// StoreProductCount returns how many products the store currently holds
	// (the previous run's size, used for the catalog-drift alert).
	StoreProductCount(ctx context.Context, storeSlug string) (count int, err error)
	// MarkScrapeFailed records that the latest scrape of the store failed,
	// so the stores page can surface a stale/broken source to the operator.
	MarkScrapeFailed(ctx context.Context, storeSlug string) (err error)
	InsertSearchLog(query string, results int) (err error)
	InsertClickLog(params catalog.ClickParams) (err error)
}
