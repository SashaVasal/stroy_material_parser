package woostore

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixtures are REAL Store API responses of stroysiti-ykt.ru (2026-07-29),
// trimmed to 3 showcase products: regular item with low_stock_remaining,
// sale item, item with null low_stock_remaining.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return b
}

func TestParsePageAndMapProduct(t *testing.T) {
	items, err := parsePage(bytes.NewReader(fixture(t, "stroysiti_products_page1.json")))
	require.NoError(t, err)
	require.Len(t, items, 3)

	t.Run("first item — full field mapping", func(t *testing.T) {
		p := mapProduct(items[0])
		assert.Equal(t, "7313", p.ExternalID)
		assert.Equal(t, "Гибкое ведро 40л сверхпрочное, оранж", p.RawName)
		assert.Equal(t, "https://stroysiti-ykt.ru/product/gibkoe-vedro-40l-sverhprochnoe-oranzh/", p.URL)
		require.NotNil(t, p.Price)
		assert.Equal(t, 800.0, *p.Price, `price "800" with currency_minor_unit 0`)
		assert.True(t, p.InStock)
		require.NotNil(t, p.Quantity)
		assert.Equal(t, 2, *p.Quantity, "low_stock_remaining is the exact stock amount")
		assert.Equal(t, "Строительные материалы", p.CategoryPath)
		assert.Empty(t, p.Unit, "the Store API exposes no unit of measure")
	})

	t.Run("sale item — prices.price is already the discounted price", func(t *testing.T) {
		p := mapProduct(items[1])
		assert.Equal(t, "7225", p.ExternalID)
		require.NotNil(t, p.Price)
		assert.Equal(t, 450.0, *p.Price, "price 450, regular_price 500")
	})

	t.Run("null low_stock_remaining — quantity unknown", func(t *testing.T) {
		p := mapProduct(items[2])
		assert.Equal(t, "7312", p.ExternalID)
		assert.True(t, p.InStock)
		assert.Nil(t, p.Quantity)
	})
}

func TestMapProductEdgeCases(t *testing.T) {
	t.Run("minor units divide the price", func(t *testing.T) {
		p := mapProduct(apiProduct{
			ID:     1,
			Prices: apiPrices{Price: "123456", CurrencyMinorUnit: 2},
		})
		require.NotNil(t, p.Price)
		assert.Equal(t, 1234.56, *p.Price)
	})

	t.Run("out of stock, empty price", func(t *testing.T) {
		p := mapProduct(apiProduct{ID: 2, IsInStock: false, Prices: apiPrices{Price: ""}})
		assert.False(t, p.InStock)
		assert.Nil(t, p.Price)
	})

	t.Run("multiple categories joined", func(t *testing.T) {
		p := mapProduct(apiProduct{
			ID:         3,
			Categories: []apiCategory{{Name: "Саморезы"}, {Name: "Дюбели"}},
		})
		assert.Equal(t, "Саморезы / Дюбели", p.CategoryPath)
	})

	t.Run("whitespace collapsed in the raw name", func(t *testing.T) {
		p := mapProduct(apiProduct{ID: 4, Name: "  Кисть  плоская\t50мм "})
		assert.Equal(t, "Кисть плоская 50мм", p.RawName)
	})
}

func TestFetchCatalog(t *testing.T) {
	var gotPerPage string
	var gotPages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/wp-json/wc/store/v1/products", r.URL.Path)
		gotPerPage = r.URL.Query().Get("per_page")
		page := r.URL.Query().Get("page")
		gotPages = append(gotPages, page)
		w.Header().Set("X-WP-Total", "4")
		w.Header().Set("X-WP-TotalPages", "2")
		if page == "2" {
			// short second page: a fresh product plus a duplicate of 7313
			_, _ = w.Write([]byte(`[
				{"id":3921,"name":"Дюбель-гвоздь Кнауф 6*40 цилиндр.","permalink":"https://stroysiti-ykt.ru/product/dyubel-gvozd/","prices":{"price":"9","regular_price":"9","sale_price":"9","currency_minor_unit":0},"is_in_stock":true,"low_stock_remaining":null,"categories":[{"id":2320,"name":"Дюбели","slug":"dyubeli"}]},
				{"id":7313,"name":"Гибкое ведро 40л сверхпрочное, оранж","permalink":"https://stroysiti-ykt.ru/product/gibkoe-vedro-40l-sverhprochnoe-oranzh/","prices":{"price":"800","regular_price":"800","sale_price":"800","currency_minor_unit":0},"is_in_stock":true,"low_stock_remaining":2,"categories":[]}
			]`))
			return
		}
		_, _ = w.Write(fixture(t, "stroysiti_products_page1.json"))
	}))
	defer srv.Close()

	c := New("stroysiti", srv.URL, Options{Delay: time.Millisecond})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)

	// 3 (page1) + 2 (page2) - 1 duplicate id 7313
	require.Len(t, items, 4)
	assert.Equal(t, "100", gotPerPage)
	assert.Equal(t, []string{"1", "2"}, gotPages, "page count taken from X-WP-TotalPages")
	assert.Equal(t, "7313", items[0].ExternalID, "first occurrence wins over the duplicate")
	assert.Equal(t, "3921", items[3].ExternalID)
	assert.Equal(t, "Строительные материалы", items[0].CategoryPath,
		"duplicate from page 2 must not overwrite the category")
}

// When X-WP-TotalPages is missing/garbled the crawl must NOT stop after page
// 1 — it walks until a short (or empty) page, so a full catalog isn't silently
// truncated to the first 100 products.
func TestFetchCatalogNoTotalPagesHeader(t *testing.T) {
	full := func(startID, n int) []byte {
		var b bytes.Buffer
		b.WriteByte('[')
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			id := startID + i
			b.WriteString(`{"id":`)
			b.WriteString(strconv.Itoa(id))
			b.WriteString(`,"name":"P`)
			b.WriteString(strconv.Itoa(id))
			b.WriteString(`","permalink":"https://x/p`)
			b.WriteString(strconv.Itoa(id))
			b.WriteString(`","prices":{"price":"10","currency_minor_unit":0},"is_in_stock":true}`)
		}
		b.WriteByte(']')
		return b.Bytes()
	}
	var gotPages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		gotPages = append(gotPages, page)
		// deliberately NO X-WP-TotalPages header
		switch page {
		case "1", "2":
			_, _ = w.Write(full((atoiOr(page, 1)-1)*pageLimit+1, pageLimit)) // full pages
		default:
			_, _ = w.Write(full(2*pageLimit+1, 5)) // page 3: short -> end
		}
	}))
	defer srv.Close()

	c := New("stroysiti", srv.URL, Options{Delay: time.Millisecond})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)
	assert.Len(t, items, 2*pageLimit+5, "all pages walked despite the missing header")
	assert.Equal(t, []string{"1", "2", "3"}, gotPages)
}

func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func TestFetchCatalogEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-WP-TotalPages", "1")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := New("stroysiti", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "0 products parsed")
}
