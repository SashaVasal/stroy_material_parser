// Package ports defines interfaces (ports) the web module depends on.
package ports

import "github.com/SashaVasal/stroy_material_parser/modules/catalog"

// ISearchPort is an outbound port for inter-module communication.
//
// Dependency direction: web -> catalog. The catalog module MUST NOT import
// the web module. Only the methods web actually needs are declared here.
type ISearchPort interface {
	SearchProducts(params catalog.SearchParams) (result []catalog.SearchItem, nextCursor string, err error)
	ListStores() (result []catalog.Store, err error)
	LogSearch(query string, results int) (err error)
	LogClick(params catalog.ClickParams) (err error)
}
