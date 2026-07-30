package tildastore

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// productHTML mirrors the server-rendered markup of a Tilda Store product page
// (verified live on kosmos-ykt.ru 2026-07-30): name in h1.js-product-name,
// numeric price in data-product-price-def.
func productHTML(name, priceDef string) string {
	return fmt.Sprintf(`<!doctype html><html><head>
<meta property="og:title" content="%[1]s">
</head><body>
<h1 class="js-store-prod-name js-product-name t-store__prod-popup__name" itemprop="name">%[1]s</h1>
<div class="t-store__prod-popup__price-value js-product-price js-store-prod-price-val"
     data-product-price-def="%[2]s" data-product-price-def-str="x">%[2]s</div>
</body></html>`, name, priceDef)
}

func TestFetchCatalog(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sitemap-store.xml":
			fmt.Fprintf(w, `<?xml version="1.0"?><sitemapindex>
			  <sitemap><loc>%[1]s/sitemap-store-part1.xml</loc></sitemap>
			  <sitemap><loc>%[1]s/sitemap-store-part2.xml</loc></sitemap>
			</sitemapindex>`, srv.URL)
		case "/sitemap-store-part1.xml":
			fmt.Fprintf(w, `<?xml version="1.0"?><urlset>
			  <url><loc>%[1]s/lkm/tproduct/790122449472-kraska-oasis-bath</loc></url>
			  <url><loc>%[1]s/instrumenti/tproduct/272756414302-valik</loc></url>
			</urlset>`, srv.URL)
		case "/sitemap-store-part2.xml":
			// second part, plus a duplicate of the first product (must be deduped)
			fmt.Fprintf(w, `<?xml version="1.0"?><urlset>
			  <url><loc>%[1]s/suhiesmesi/tproduct/532474409172-shtukaturka</loc></url>
			  <url><loc>%[1]s/lkm/tproduct/790122449472-kraska-oasis-bath</loc></url>
			</urlset>`, srv.URL)
		case "/lkm/tproduct/790122449472-kraska-oasis-bath":
			fmt.Fprint(w, productHTML("Краска для влаж. помещений OASIS BATHROOM A п/мат 0,9л", "1112.0000"))
		case "/instrumenti/tproduct/272756414302-valik":
			fmt.Fprint(w, productHTML("Валик малярный 250 мм", "0.0000")) // no price
		case "/suhiesmesi/tproduct/532474409172-shtukaturka":
			fmt.Fprint(w, productHTML("Штукатурка гипсовая 30 кг", "615.0000"))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New("kosmos", srv.URL, Options{Delay: time.Millisecond})
	items, err := c.FetchCatalog(context.Background())
	require.NoError(t, err)

	// 3 unique products (the duplicated 790122449472 collapses to one)
	require.Len(t, items, 3)

	byID := map[string]int{}
	for i, it := range items {
		byID[it.ExternalID] = i
	}

	paint := items[byID["790122449472"]]
	assert.Equal(t, "Краска для влаж. помещений OASIS BATHROOM A п/мат 0,9л", paint.RawName)
	assert.Equal(t, "lkm", paint.CategoryPath, "first path segment before /tproduct/")
	assert.Equal(t, srv.URL+"/lkm/tproduct/790122449472-kraska-oasis-bath", paint.URL)
	require.NotNil(t, paint.Price)
	assert.Equal(t, 1112.0, *paint.Price)
	assert.True(t, paint.InStock)

	valik := items[byID["272756414302"]]
	assert.Nil(t, valik.Price, "price 0 -> no price")
	assert.False(t, valik.InStock)
}

func TestFetchCatalogNoProducts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sitemap-store.xml") {
			fmt.Fprint(w, `<?xml version="1.0"?><urlset></urlset>`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := New("kosmos", srv.URL, Options{Delay: time.Millisecond})
	_, err := c.FetchCatalog(context.Background())
	assert.ErrorContains(t, err, "no product URLs")
}

func TestProductIDAndCategory(t *testing.T) {
	assert.Equal(t, "790122449472", productID("https://x/lkm/tproduct/790122449472-kraska"))
	assert.Equal(t, "", productID("https://x/lkm/some-page"))
	assert.Equal(t, "lkm", categoryFromURL("https://x/lkm/tproduct/790122449472-kraska"))
	assert.Equal(t, "", categoryFromURL("https://x/tproduct/1-x")) // no category segment
}
