package ventureapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixtures are REAL API responses of planeta-electro.com (2026-07-28),
// trimmed to a few sections/products: exact field set, string-encoded
// numbers, section tree nesting.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return b
}

func TestLeaves(t *testing.T) {
	var tree map[string]*treeNode
	require.NoError(t, json.Unmarshal(fixture(t, "venture_catalog_all.json"), &tree))

	got := leaves(tree, "")

	require.Len(t, got, 3)
	assert.Equal(t, "2e90087541eb11f1a2bb000c29d1f857", got[0].uuid)
	assert.Equal(t, "Инженерные системы / Водонагревательное оборудование / Водонагреватели", got[0].path)
	assert.Equal(t, "349038ff41eb11f1a2bb000c29d1f857", got[1].uuid)
	assert.Equal(t, "Инженерные системы / Канализация / Канализация пластиковая", got[2].path,
		"leaves ordered by section id, non-leaf levels never emitted")
}

func TestFetchCatalog(t *testing.T) {
	var gotShop, gotLimit string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/catalog/all":
			_, _ = w.Write(fixture(t, "venture_catalog_all.json"))
		case "/api/catalog/uuid/2e90087541eb11f1a2bb000c29d1f857/products":
			gotShop = r.URL.Query().Get("shop")
			gotLimit = r.URL.Query().Get("limit")
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write(fixture(t, "venture_products_vodonagrevateli_page2.json"))
				return
			}
			_, _ = w.Write(fixture(t, "venture_products_vodonagrevateli_page1.json"))
		case "/api/catalog/uuid/349038ff41eb11f1a2bb000c29d1f857/products":
			_, _ = w.Write(fixture(t, "venture_products_ten_page1.json"))
		default: // канализация — empty section
			_, _ = w.Write([]byte(`{"from_cache":false,"products":[],"pages":1,"productsCount":0}`))
		}
	}))
	defer srv.Close()

	c := New("planeta", srv.URL, "pe", Options{Delay: time.Millisecond})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)

	// 2 (page1) + 1 (page2) + 2 (ТЭН) - 1 duplicate id 15456 across sections
	require.Len(t, items, 4)
	assert.Equal(t, "pe", gotShop, "shop code goes into every products query")
	assert.Equal(t, "100", gotLimit)

	t.Run("first item — full field mapping", func(t *testing.T) {
		it := items[0]
		// double space in the raw name must be collapsed
		assert.Equal(t, "Водонагреватель накопительный Ballu BWH/S 10 Capsule U", it.RawName)
		assert.Equal(t, "15456", it.ExternalID)
		assert.Equal(t, srv.URL+"/product/vodonagrevatel-nakopitelnyy-ballu-bwh-s-10-capsule-u-15456", it.URL)
		assert.Equal(t, "Инженерные системы / Водонагревательное оборудование / Водонагреватели", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 6740.0, *it.Price)
		assert.Equal(t, "шт.", it.Unit)
		assert.False(t, it.InStock, "quantity 0.000 -> out of stock")
		require.NotNil(t, it.Quantity)
		assert.Equal(t, 0, *it.Quantity)
	})

	t.Run("quantity sums city warehouses", func(t *testing.T) {
		it := items[1]
		assert.Equal(t, "3951", it.ExternalID)
		require.NotNil(t, it.Quantity)
		assert.Equal(t, 148, *it.Quantity)
		assert.True(t, it.InStock)
	})

	t.Run("sale price wins over base price", func(t *testing.T) {
		it := items[2] // page 2 follows the pages counter
		assert.Equal(t, "13787", it.ExternalID)
		require.NotNil(t, it.Price)
		assert.Equal(t, 20.0, *it.Price, "offer_price 20.00, price 31.00")
	})

	t.Run("duplicate across sections skipped, unique kept", func(t *testing.T) {
		it := items[3]
		assert.Equal(t, "15453", it.ExternalID)
		assert.Equal(t, "Инженерные системы / Водонагревательное оборудование / ТЭН", it.CategoryPath)
	})
}

func TestFetchCatalogEmptyTree(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := New("planeta", srv.URL, "pe", Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "empty catalog tree")
}
