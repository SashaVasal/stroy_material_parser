package opencarthtml

import (
	"os"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const baseURL = "https://xn--h1adyd2de.xn--80aahja8acxii0o.xn--p1ai"

// Fixtures are assembled from REAL data scraped from якутия.галереяпола.рф
// (2026-07-29): real names, prices, hidden price inputs, URL structure,
// left-menu categories and SEO pagination markup.
func loadFixture(t *testing.T, name string) *goquery.Document {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	require.NoError(t, err)
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	require.NoError(t, err)
	return doc
}

func TestParseListing(t *testing.T) {
	items, maxPage := ParseListing(loadFixture(t, "galereya_listing_page1.html"), baseURL)

	assert.Equal(t, 1, maxPage, "«страниц: 1», no pageN links")
	require.Len(t, items, 6)

	t.Run("first item — full field mapping", func(t *testing.T) {
		it := items[0]
		// trailing space in the raw name must be trimmed
		assert.Equal(t, "Искусственная трава для теннисных кортов", it.RawName)
		assert.Equal(t, "6588", it.ExternalID, "data-item of the hidden price input")
		assert.Equal(t, baseURL+"/iskusstvennaya-trava-dlya-tennisnogo-korta/iskusstvennaya-trava-dlya-tennisnyh-kortov.html", it.URL)
		assert.Equal(t, "iskusstvennaya-trava-dlya-tennisnogo-korta", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 1590.0, *it.Price, "clean number from input[name=item_price]@value")
		assert.Equal(t, "м2", it.Unit, "unit from the «руб./м2» price tail")
		assert.True(t, it.InStock, "no stock state in listings -> listed = available")
		assert.Nil(t, it.Quantity, "template carries no quantity")
	})

	t.Run("prices from hidden inputs", func(t *testing.T) {
		require.NotNil(t, items[1].Price)
		assert.Equal(t, 360.0, *items[1].Price)
		require.NotNil(t, items[3].Price)
		assert.Equal(t, 690.0, *items[3].Price)
		require.NotNil(t, items[5].Price)
		assert.Equal(t, 1130.0, *items[5].Price) // text shows "1 130.00"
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

func TestParseListingPagedWithDiscount(t *testing.T) {
	items, maxPage := ParseListing(loadFixture(t, "galereya_laminat_page2.html"), baseURL)

	assert.Equal(t, 7, maxPage, "from /laminat/page7/ links and «страниц: 7»")
	require.Len(t, items, 4)

	t.Run("discounted item — item_special wins over crossed-out old price", func(t *testing.T) {
		it := items[0]
		assert.Equal(t, "Ламинат AGT Effect Premium ДУБ LOGAN PRK914", it.RawName)
		assert.Equal(t, "8316", it.ExternalID, "data-item of input[name=item_special]")
		require.NotNil(t, it.Price)
		assert.Equal(t, 1360.0, *it.Price, "1360, not old 2 190")
		assert.Equal(t, "м2", it.Unit, "unit from the .price-new text")
		assert.Equal(t, "laminat-ot-proizvoditelya-agt / laminat-agt-effect-premium", it.CategoryPath)
	})

	t.Run("regular items", func(t *testing.T) {
		assert.Equal(t, "8428", items[1].ExternalID)
		require.NotNil(t, items[1].Price)
		assert.Equal(t, 1045.0, *items[1].Price)
		assert.Equal(t, "aberhof-1 / abrehof-shtorm-s-faskoj", items[1].CategoryPath)
	})
}

func TestParseSections(t *testing.T) {
	sections := ParseSections(loadFixture(t, "galereya_listing_page1.html"))

	// the left menu carries 20 top-level categories; nested sub_category
	// lists must be skipped — parent listings include their products
	require.Len(t, sections, 20)
	assert.Equal(t, "/kvarcevyj-laminat-spc/", sections[0])
	assert.Contains(t, sections, "/laminat/")
	assert.Contains(t, sections, "/iskusstvennaya-trava/")
	assert.NotContains(t, sections, "/iskusstvennaya-trava/dekorativnaya-iskusstvennaya-trava/", "subcategory must not be crawled separately")
}

func TestParseHelpers(t *testing.T) {
	t.Run("externalID", func(t *testing.T) {
		assert.Equal(t, "laminat-taiga-dub-sayany", externalID("/laminat-taiga/laminat-taiga-pervaya-sibirskaya/laminat-taiga-dub-sayany.html"))
		assert.Equal(t, "", externalID("/"))
	})

	t.Run("categoryPath", func(t *testing.T) {
		assert.Equal(t, "laminat-taiga / laminat-taiga-pervaya-sibirskaya", categoryPath("/laminat-taiga/laminat-taiga-pervaya-sibirskaya/laminat-taiga-dub-sayany.html"))
		assert.Equal(t, "", categoryPath("/product.html"))
	})

	t.Run("parsePrice", func(t *testing.T) {
		cases := []struct {
			in   string
			want float64
			ok   bool
		}{
			{"1590", 1590, true},
			{"1 590.00 руб./м2", 1590, true},
			{"1 130.00", 1130, true},
			{"360.00 руб./м2", 360, true},
			{"2,90", 2.9, true},
			{"", 0, false},
			{"Цену уточняйте", 0, false},
			{"0", 0, false},
		}
		for _, c := range cases {
			v, ok := parsePrice(c.in)
			assert.Equal(t, c.ok, ok, c.in)
			if c.ok {
				assert.Equal(t, c.want, v, c.in)
			}
		}
	})
}
