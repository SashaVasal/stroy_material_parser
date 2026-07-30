package its96api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Shapes mirror real api.its96.ru responses (verified live 2026-07-30).
const categoryJSON = `[
  {"id":1,"name":"Пенополистирол","uuid":"cat-1","subcategories":[
    {"id":1,"name":"Пенополистирол М25","uuid":"sub-1","parent_uuid":"cat-1"}
  ]},
  {"id":2,"name":"Металлопрокат","uuid":"cat-2","subcategories":[]}
]`

func TestFetchCatalog(t *testing.T) {
	var gotPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/landing/category/":
			_, _ = w.Write([]byte(categoryJSON))
		case "/api/v1/landing/category/cat-1/subcategory/sub-1/items/":
			_, _ = w.Write([]byte(`[
			  {"uuid":"p-1","name":"Пенополистирол М25, 50 мм","price":"378.00","unit_of_measurement":"шт","images":["https://x/a.png"]},
			  {"uuid":"p-2","name":"Пенополистирол М25, 100 мм","price":"756.00","unit_of_measurement":"шт","images":[]}
			]`))
		case "/api/v1/landing/category/cat-1/items/":
			// category sweep repeats subcategory goods (must be deduped) plus one extra
			_, _ = w.Write([]byte(`[
			  {"uuid":"p-1","name":"Пенополистирол М25, 50 мм","price":"378.00","unit_of_measurement":"шт"},
			  {"uuid":"p-3","name":"Ящик из пенополистирола","price":"0.00","unit_of_measurement":"шт"}
			]`))
		case "/api/v1/landing/category/cat-2/items/":
			_, _ = w.Write([]byte(`[
			  {"uuid":"m-1","name":"Профнастил С8","price":"1200.50","unit_of_measurement":"м2"}
			]`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New("intehstroy", srv.URL, Options{Delay: time.Millisecond})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)

	// p-1, p-2 (subcategory) + p-3 (category sweep) + m-1 (cat-2). p-1 from the
	// sweep is a duplicate and dropped; p-3 has price 0 -> kept but no price.
	require.Len(t, items, 4)

	byID := map[string]int{}
	for i, it := range items {
		byID[it.ExternalID] = i
	}
	require.Contains(t, byID, "p-1")

	p1 := items[byID["p-1"]]
	assert.Equal(t, "Пенополистирол М25, 50 мм", p1.RawName)
	require.NotNil(t, p1.Price)
	assert.Equal(t, 378.0, *p1.Price)
	assert.Equal(t, "шт", p1.Unit)
	assert.True(t, p1.InStock)
	assert.Equal(t, "https://www.its96.ru/product/p-1", p1.URL)
	assert.Equal(t, "Пенополистирол / Пенополистирол М25", p1.CategoryPath,
		"subcategory item keeps the specific path")

	m1 := items[byID["m-1"]]
	assert.Equal(t, "Металлопрокат", m1.CategoryPath, "category-level item uses the category name")
	require.NotNil(t, m1.Price)
	assert.Equal(t, 1200.5, *m1.Price)

	p3 := items[byID["p-3"]]
	assert.Nil(t, p3.Price, "price 0 -> no price")
	assert.False(t, p3.InStock, "no positive price -> not in stock")
}

func TestFetchCatalogEmptyCategoryList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := New("intehstroy", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "empty category list")
}

func TestFetchCatalogZeroProducts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/category/") {
			_, _ = w.Write([]byte(`[{"id":2,"name":"Пусто","uuid":"cat-2","subcategories":[]}]`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := New("intehstroy", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "0 products parsed")
}
