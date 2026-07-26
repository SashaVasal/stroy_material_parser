// Package dto maps HTTP requests/responses to and from domain entities.
// Domain entities are never bound directly to HTTP requests.
package dto

import (
	"strings"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
)

type SearchRequest struct {
	Query       string `query:"q"`
	InStockOnly bool   `query:"in_stock"`
	Stores      string `query:"stores"` // comma-separated slugs
	Sort        string `query:"sort"`
	Cursor      string `query:"cursor"`
	Limit       int    `query:"limit"`
}

func (r SearchRequest) ToSearchParams() catalog.SearchParams {
	var slugs []string
	if r.Stores != "" {
		for _, s := range strings.Split(r.Stores, ",") {
			if s = strings.TrimSpace(s); s != "" {
				slugs = append(slugs, s)
			}
		}
	}
	return catalog.SearchParams{
		Query:       r.Query,
		InStockOnly: r.InStockOnly,
		StoreSlugs:  slugs,
		Sort:        r.Sort,
		Cursor:      r.Cursor,
		Limit:       r.Limit,
	}
}
