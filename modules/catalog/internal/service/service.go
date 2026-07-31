// Package service is the hexagon core of the catalog module.
// No Echo, no sql, no squirrel imports here — only domain + ports + pkg/errors.
package service

import (
	"context"
	"strings"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/catalog/internal/ports"
	"github.com/SashaVasal/stroy_material_parser/pkg/errors"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type CatalogService struct {
	repo ports.ICatalogRepository
}

func NewCatalogService(repo ports.ICatalogRepository) (service *CatalogService) {
	return &CatalogService{repo: repo}
}

// SearchProducts normalizes the query with the SAME pipeline used at indexing
// time (critical invariant: query and data must pass through one pipeline).
func (s *CatalogService) SearchProducts(params catalog.SearchParams) (result []catalog.SearchItem, nextCursor string, err error) {
	params.Query = strings.TrimSpace(params.Query)
	if params.Query == "" {
		return nil, "", errors.NewValidationError(errEmptyQuery)
	}
	params.Query = NormalizeName(params.Query)

	if params.Limit <= 0 {
		params.Limit = defaultLimit
	}
	if params.Limit > maxLimit {
		params.Limit = maxLimit
	}
	switch params.Sort {
	case catalog.SortRelevance, catalog.SortPriceAsc, catalog.SortPriceDesc:
	default:
		params.Sort = catalog.SortRelevance
	}

	return s.repo.SearchProducts(params)
}

func (s *CatalogService) ListStores() (result []catalog.Store, err error) {
	return s.repo.ListStores()
}

// ReplaceStoreCatalog normalizes every product and extracts attributes before
// handing the set to the repository for an atomic swap.
func (s *CatalogService) ReplaceStoreCatalog(ctx context.Context, storeSlug string, products []catalog.Product) (count int, err error) {
	if storeSlug == "" {
		return 0, errors.NewValidationError(errEmptySlug)
	}
	for i := range products {
		products[i].NormName = NormalizeName(products[i].RawName)
		products[i].Attrs = ExtractAttrs(products[i].NormName)
	}
	return s.repo.ReplaceStoreCatalog(ctx, storeSlug, products)
}

func (s *CatalogService) StoreProductCount(ctx context.Context, storeSlug string) (count int, err error) {
	return s.repo.StoreProductCount(ctx, storeSlug)
}

func (s *CatalogService) MarkScrapeFailed(ctx context.Context, storeSlug string) (err error) {
	return s.repo.MarkScrapeFailed(ctx, storeSlug)
}

func (s *CatalogService) LogSearch(query string, results int) (err error) {
	return s.repo.InsertSearchLog(query, results)
}

// LogClick records a result-click. The endpoint is public, so fields are
// length-capped defensively; an empty URL is a no-op (nothing to attribute).
func (s *CatalogService) LogClick(params catalog.ClickParams) (err error) {
	params.URL = strings.TrimSpace(params.URL)
	if params.URL == "" {
		return nil
	}
	params.Query = truncate(strings.TrimSpace(params.Query), 300)
	params.StoreSlug = truncate(strings.TrimSpace(params.StoreSlug), 100)
	params.ProductName = truncate(strings.TrimSpace(params.ProductName), 500)
	params.URL = truncate(params.URL, 2000)
	return s.repo.InsertClickLog(params)
}

func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max]
	}
	return s
}

type validationErr string

func (e validationErr) Error() string { return string(e) }

const (
	errEmptyQuery validationErr = "query must not be empty"
	errEmptySlug  validationErr = "store slug must not be empty"
)
