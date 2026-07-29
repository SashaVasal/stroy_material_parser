package unisiter

import (
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixture is assembled from REAL data scraped from электроснаб-якутск.рф
// (2026-07-29): real names, microdata prices, availability links, data-max-store
// stock counters, URL structure and the ?p= pagination block.
func loadFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	require.NoError(t, err)
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	require.NoError(t, err)
	return doc
}

const baseURL = "https://xn----7sbdozdabujvnffip1nxb.xn--p1ai"

func TestParseListing(t *testing.T) {
	items, maxPage := ParseListing(loadFixture(t, "elektrosnab_listing_page1.html"), baseURL, "drayver_svetodiodnyiy")

	assert.Equal(t, 8, maxPage, "max page from ?p= links in div.pagination")
	require.Len(t, items, 4)

	t.Run("first item — full field mapping", func(t *testing.T) {
		it := items[0]
		assert.Equal(t, "Драйвер 71 461 ND-P30-IP20-12V Navigator 71461", it.RawName)
		assert.Equal(t, "31683", it.ExternalID, "numeric id from the URL tail")
		assert.Equal(t, baseURL+"/shop/goods/drayver_71_461_ND_P30_IP20_12V_Navigator_71461-31683", it.URL)
		assert.Equal(t, "drayver_svetodiodnyiy", it.CategoryPath, "crawled section slug — flat URLs carry no hierarchy")
		assert.Nil(t, it.Price, `meta[itemprop=price] content="" -> nil price`)
		assert.Equal(t, "", it.Unit, "template carries no unit")
		assert.False(t, it.InStock, "schema.org/PreOrder = to order only")
		assert.Nil(t, it.Quantity, "card without a cart widget -> unknown")
	})

	t.Run("availability from schema.org microdata", func(t *testing.T) {
		assert.True(t, items[1].InStock, "InStock link -> in stock")
		assert.False(t, items[2].InStock, "PreOrder link -> not in stock")
		assert.True(t, items[3].InStock)
	})

	t.Run("price from meta content", func(t *testing.T) {
		assert.Nil(t, items[1].Price, "InStock item may still have no price")
		require.NotNil(t, items[2].Price)
		assert.Equal(t, 1032.99, *items[2].Price, `content="1032.99", not the rendered "1 032,99 ₽"`)
		require.NotNil(t, items[3].Price)
		assert.Equal(t, 1500.0, *items[3].Price)
	})

	t.Run("quantity from buy button data-max-store", func(t *testing.T) {
		require.NotNil(t, items[2].Quantity)
		assert.Equal(t, 0, *items[2].Quantity, "PreOrder card with a cart widget -> 0 in stock")
		require.NotNil(t, items[3].Quantity)
		assert.Equal(t, 5, *items[3].Quantity)
	})

	t.Run("no duplicate external ids", func(t *testing.T) {
		seen := map[string]bool{}
		for _, it := range items {
			assert.NotEmpty(t, it.ExternalID)
			assert.False(t, seen[it.ExternalID], "dup id %s", it.ExternalID)
			seen[it.ExternalID] = true
		}
	})
}

func TestSectionTiles(t *testing.T) {
	// a listing page carries no ul.dots subcategory tiles — nothing to descend into
	assert.Empty(t, sectionTiles(loadFixture(t, "elektrosnab_listing_page1.html")))

	// category index markup as rendered on /shop/category/ and parent sections
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
		<main><ul class="dots ">
			<li><a href="/shop/in_stock/"><div class="name">Товары в наличии</div></a></li>
			<li><a href="/shop/osveschenie/"><div class="name">Освещение</div></a></li>
			<li><a href="/shop/osveschenie/"><div class="name">дубль</div></a></li>
			<li><a href="/shop/goods/lampa-123"><div class="name">не раздел</div></a></li>
			<li><a href="/shop/kabeli_provoda_i_aksessuaryi/"><div class="name">Кабели</div></a></li>
		</ul></main>`))
	require.NoError(t, err)
	assert.Equal(t, []string{"/shop/osveschenie/", "/shop/kabeli_provoda_i_aksessuaryi/"}, sectionTiles(doc),
		"virtual in_stock, duplicates and product links are skipped")
}

func TestParseHelpers(t *testing.T) {
	t.Run("externalID", func(t *testing.T) {
		assert.Equal(t, "31683", externalID("/shop/goods/drayver_71_461_ND_P30_IP20_12V_Navigator_71461-31683"))
		assert.Equal(t, "37889", externalID("/shop/goods/blok-pitaniya-37889/"))
		assert.Equal(t, "nodash", externalID("/shop/goods/nodash"))
	})

	t.Run("sectionSlug", func(t *testing.T) {
		assert.Equal(t, "osveschenie", sectionSlug("/shop/osveschenie/"))
		assert.Equal(t, "drayver_svetodiodnyiy", sectionSlug("/shop/drayver_svetodiodnyiy"))
	})
}
