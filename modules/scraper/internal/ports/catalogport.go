// Package ports defines interfaces (ports) the scraper core depends on.
package ports

import (
	"context"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
)

// ICatalogPort is an outbound port for inter-module communication.
//
// Dependency direction: scraper -> catalog. The catalog module MUST NOT
// import the scraper module. Only the methods scraper actually needs are
// declared here (interface segregation), not catalog's full service API.
type ICatalogPort interface {
	ReplaceStoreCatalog(ctx context.Context, storeSlug string, products []catalog.Product) (count int, err error)
	// StoreProductCount is the store's size before this run — the baseline
	// for the ±30% drift alert. Read from the DB so the check survives the
	// one-shot cron process (in-memory state would always be empty).
	StoreProductCount(ctx context.Context, storeSlug string) (count int, err error)
	// MarkScrapeFailed flags a failed scrape so a persistently broken source
	// is visible on the stores page, not just in the logs.
	MarkScrapeFailed(ctx context.Context, storeSlug string) (err error)
}
