package cms3api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixtures are REAL sant-ot.ru responses (2026-07-29), trimmed to a few
// goods/menu branches: exact field set, string-encoded numbers, null
// project_id, the icon-only duplicate menu anchors.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return b
}

const emptyGoods = `{"success":1,"perpage":"18","goods":[]}`

func newTestServer(t *testing.T) (*httptest.Server, *[]string, *string) {
	t.Helper()
	var posts []string
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			require.Equal(t, "/catalog", r.URL.Path)
			_, _ = w.Write(fixture(t, "santot_catalog_menu.html"))
			return
		}
		require.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Contains(t, r.Header.Get("User-Agent"), "Mozilla/5.0")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		posts = append(posts, r.URL.Path)
		switch r.URL.Path {
		case "/catalog/dushevye-stojki":
			_, _ = w.Write(fixture(t, "santot_goods.json"))
		case "/catalog/bytovaya-santehnika": // parent: duplicate + one extra good
			_, _ = w.Write(fixture(t, "santot_goods_parent.json"))
		default:
			_, _ = w.Write([]byte(emptyGoods))
		}
	}))
	return srv, &posts, &gotBody
}

func TestFetchCatalog(t *testing.T) {
	srv, posts, gotBody := newTestServer(t)
	defer srv.Close()

	c := New("santot", srv.URL, Options{Delay: time.Millisecond})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)

	assert.Equal(t, `{"action":"init"}`, *gotBody)
	// menu leaves first (specific CategoryPath wins the dedup), parents after
	assert.Equal(t, []string{
		"/catalog/truby-i-fitingi",
		"/catalog/smesiteli",
		"/catalog/dushevye-stojki",
		"/catalog/inzhenernaya-santehnika",
		"/catalog/bytovaya-santehnika",
	}, *posts)

	// 3 (душевые стойки) + 2 (бытовая) - 1 duplicate good_id 2037
	require.Len(t, items, 4)

	t.Run("first item — full field mapping", func(t *testing.T) {
		it := items[0]
		assert.Equal(t, "2037", it.ExternalID, "good_id is the canonical id")
		assert.Equal(t, "V-0027 Душевая лейка VIKO стационарная круглая металл", it.RawName)
		assert.Equal(t, srv.URL+"/good/v-0027-dushevaya-lejka-viko-stacionarnaya-kruglaya-metall", it.URL)
		assert.Equal(t, "Бытовая сантехника / Душевые стойки", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 2390.0, *it.Price)
		assert.True(t, it.InStock, "no stock data in the API — priced good is assumed sellable")
		assert.Nil(t, it.Quantity, "exact stock amounts are not exposed")
		assert.Empty(t, it.Unit, "units are not exposed")
	})

	t.Run("null project_id row still decodes", func(t *testing.T) {
		assert.Equal(t, "2324", items[1].ExternalID)
	})

	t.Run("double space in raw name collapsed", func(t *testing.T) {
		assert.Equal(t, "V-0055 Душевая лейка VIKO стационарная квадратная 250*250мм (нерж)", items[2].RawName)
	})

	t.Run("duplicate across categories skipped, unique kept with parent path", func(t *testing.T) {
		it := items[3]
		assert.Equal(t, "2264", it.ExternalID)
		assert.Equal(t, "Бытовая сантехника", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 7450.0, *it.Price)
	})
}

func TestFetchCatalogExplicitSections(t *testing.T) {
	srv, posts, _ := newTestServer(t)
	defer srv.Close()

	c := New("santot", srv.URL, Options{
		Sections: []string{"catalog/dushevye-stojki"}, // leading slash optional
		Delay:    time.Millisecond,
	})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)

	assert.Equal(t, []string{"/catalog/dushevye-stojki"}, *posts, "no menu discovery for explicit sections")
	require.Len(t, items, 3)
	assert.Equal(t, "dushevye-stojki", items[0].CategoryPath, "slug fallback when the menu name is unknown")
}

func TestFetchCatalogAllCategoriesEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write(fixture(t, "santot_catalog_menu.html"))
			return
		}
		_, _ = w.Write([]byte(emptyGoods))
	}))
	defer srv.Close()

	c := New("santot", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "0 products parsed")
}

func TestFetchCatalogNoMenu(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body>ничего</body></html>`))
	}))
	defer srv.Close()

	c := New("santot", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "no categories")
}

func TestFetchCatalogNotACategory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write(fixture(t, "santot_catalog_menu.html"))
			return
		}
		_, _ = w.Write([]byte(`{"success":0}`))
	}))
	defer srv.Close()

	c := New("santot", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "success=0")
}
