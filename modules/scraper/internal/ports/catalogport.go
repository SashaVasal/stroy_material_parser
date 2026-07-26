// Package ports defines interfaces (ports) the scraper core depends on.
package ports

import "github.com/SashaVasal/stroy_material_parser/modules/catalog"

// ICatalogPort is an outbound port for inter-module communication.
//
// Dependency direction: scraper -> catalog. The catalog module MUST NOT
// import the scraper module. Only the methods scraper actually needs are
// declared here (interface segregation), not catalog's full service API.
type ICatalogPort interface {
	ReplaceStoreCatalog(storeSlug string, products []catalog.Product) (count int, err error)
}
