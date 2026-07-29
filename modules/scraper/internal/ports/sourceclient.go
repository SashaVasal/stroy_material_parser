package ports

import (
	"context"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
)

// ISourceClient is an outbound port to one external store website/API.
// Implementations live in internal/adapter/sourceclient/ (bitrix HTML,
// Venture-group JSON API, YML feeds, mock).
type ISourceClient interface {
	StoreSlug() string
	// FetchCatalog returns the full product list of the source. The context
	// carries the run's deadline/cancellation so a multi-hour crawl aborts on
	// shutdown. Implementations MUST be polite: <=1 req/sec per site, browser UA.
	FetchCatalog(ctx context.Context) (products []catalog.Product, err error)
}
