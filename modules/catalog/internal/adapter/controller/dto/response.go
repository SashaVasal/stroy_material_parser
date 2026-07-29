package dto

import "github.com/SashaVasal/stroy_material_parser/modules/catalog"

type SearchItemResponse struct {
	Name      string   `json:"name"`
	Price     *float64 `json:"price"`
	Unit      string   `json:"unit,omitempty"`
	InStock   bool     `json:"inStock"`
	Quantity  *int     `json:"quantity,omitempty"`
	URL       string   `json:"url"`
	Category  string   `json:"category,omitempty"`
	StoreName string   `json:"storeName"`
	StoreSlug string   `json:"storeSlug"`
}

type SearchResponse struct {
	Items      []SearchItemResponse `json:"items"`
	NextCursor string               `json:"nextCursor,omitempty"`
}

func FromSearchItemsToResponse(items []catalog.SearchItem, nextCursor string) SearchResponse {
	resp := SearchResponse{Items: make([]SearchItemResponse, 0, len(items)), NextCursor: nextCursor}
	for _, it := range items {
		resp.Items = append(resp.Items, SearchItemResponse{
			Name:      it.RawName,
			Price:     it.Price,
			Unit:      it.Unit,
			InStock:   it.InStock,
			Quantity:  it.Quantity,
			URL:       it.URL,
			Category:  it.CategoryPath,
			StoreName: it.StoreName,
			StoreSlug: it.StoreSlug,
		})
	}
	return resp
}

func FromStoreListToResponse(stores []catalog.Store) []catalog.Store {
	// Store is already a plain serializable struct; kept as a mapper seam
	// so the HTTP shape can diverge from the domain later without breakage.
	return stores
}
