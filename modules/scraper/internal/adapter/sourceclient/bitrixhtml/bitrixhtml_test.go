package bitrixhtml

import (
	"os"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixtures are assembled from REAL data scraped from the shops
// (2026-07-26): real names, prices, stock labels and URL structure,
// exact Bitrix card nesting per template.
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
	items, maxPage := ParseListing(loadFixture(t, "metalltorg_samorezy_page1.html"), "https://metalltorg.biz", ProfileAspro)

	assert.Equal(t, 15, maxPage, "max page from ?PAGEN_1= links")
	require.Len(t, items, 13)

	t.Run("first item — full field mapping", func(t *testing.T) {
		it := items[0]
		// double space in the raw name must be collapsed
		assert.Equal(t, "Саморез кровельный оцинкованный 4,8х29 мм (упак. 350шт) SteelRex", it.RawName)
		assert.Equal(t, "203190", it.ExternalID)
		assert.Equal(t, "https://metalltorg.biz/catalog/krepezh/samorezy/samorezy_krovelnye_i_fasadnye/samorezy_krovelnye_otsinkovannye/203190/", it.URL)
		assert.Equal(t, "krepezh / samorezy / samorezy_krovelnye_i_fasadnye / samorezy_krovelnye_otsinkovannye", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 983.0, *it.Price)
		assert.Equal(t, "уп.", it.Unit)
		assert.True(t, it.InStock)
		require.NotNil(t, it.Quantity)
		assert.Equal(t, 33, *it.Quantity, "stepper data-max")
	})

	t.Run("quantity from stepper data-max", func(t *testing.T) {
		require.NotNil(t, items[2].Quantity)
		assert.Equal(t, 172, *items[2].Quantity)
		assert.Nil(t, items[1].Quantity, "card without counter -> unknown")
		assert.Nil(t, items[12].Quantity, "out of stock -> no counter")
	})

	t.Run("price with thousands space", func(t *testing.T) {
		require.NotNil(t, items[2].Price)
		assert.Equal(t, 1048.0, *items[2].Price) // "1 048"
		require.NotNil(t, items[8].Price)
		assert.Equal(t, 1881.0, *items[8].Price) // "1 881"
	})

	t.Run("stock labels", func(t *testing.T) {
		assert.True(t, items[1].InStock, "Достаточно = in stock")
		assert.True(t, items[6].InStock, "Мало = in stock")
		assert.False(t, items[12].InStock, "Нет в наличии = out of stock")
	})

	t.Run("item without price", func(t *testing.T) {
		assert.Nil(t, items[12].Price, "«Цену уточняйте» -> nil price")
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

func TestParseListingCapitalim(t *testing.T) {
	items, maxPage := ParseListing(loadFixture(t, "skladremonta_laminat_page1.html"), "https://yakutia.skladremonta.ru", ProfileCapitalim)

	assert.Equal(t, 4, maxPage)
	require.Len(t, items, 3)

	t.Run("discounted item — new price wins over crossed-out old", func(t *testing.T) {
		it := items[0]
		assert.Equal(t, "Ламинат Egger Pro Pronto H2187 32 класс дуб орвието толщина 8 мм 1292 мм*192 мм", it.RawName)
		assert.Equal(t, "380963", it.ExternalID, "data-id attr, not URL slug")
		assert.Equal(t, "https://yakutia.skladremonta.ru/catalog/napolnye_pokrytiya/laminat/laminat_32_klass_egger_woodstyle_pronto_h2187_dub_orvieto_1292_192_8_mm/", it.URL)
		assert.Equal(t, "napolnye_pokrytiya / laminat", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 898.0, *it.Price, "898, not old 1 167")
		assert.Equal(t, "", it.Unit, "template carries no unit")
		assert.True(t, it.InStock, "«Доставим 14 августа» = available")
		assert.Nil(t, it.Quantity, "template carries no stepper")
	})

	t.Run("single price with руб. tail", func(t *testing.T) {
		require.NotNil(t, items[1].Price)
		assert.Equal(t, 947.0, *items[1].Price)
		require.NotNil(t, items[2].Price)
		assert.Equal(t, 1195.0, *items[2].Price)
	})
}

func TestParseListingAsproPremier(t *testing.T) {
	items, maxPage := ParseListing(loadFixture(t, "sibnord_krepezh_page1.html"), "https://sibnord.ru", ProfileAsproPremier)

	assert.Equal(t, 77, maxPage, "max page from ?PAGEN_1= links")
	require.Len(t, items, 3)

	t.Run("first item — full field mapping", func(t *testing.T) {
		it := items[0]
		assert.Equal(t, "Коуш DIN6899 10мм", it.RawName)
		assert.Equal(t, "https://sibnord.ru/catalog/krepezhnye_izdeliya_/tsepi_trosy/koush_din6899_10mm/", it.URL)
		assert.Equal(t, "koush_din6899_10mm", it.ExternalID, "URL slug, card has no clean data-id")
		assert.Equal(t, "krepezhnye_izdeliya_ / tsepi_trosy", it.CategoryPath)
		require.NotNil(t, it.Price)
		assert.Equal(t, 24.0, *it.Price, "text «24 ₽» in .price__new-val")
		assert.True(t, it.InStock, "no text stock label -> assume in stock")
		require.NotNil(t, it.Quantity)
		assert.Equal(t, 20, *it.Quantity, "basket button data-max")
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

func TestParseHelpers(t *testing.T) {
	t.Run("externalID", func(t *testing.T) {
		assert.Equal(t, "203190", externalID("/catalog/krepezh/samorezy/x/203190/"))
		assert.Equal(t, "", externalID("/"))
	})

	t.Run("categoryPath", func(t *testing.T) {
		assert.Equal(t, "krepezh / samorezy", categoryPath("/catalog/krepezh/samorezy/203190/"))
		assert.Equal(t, "", categoryPath("/catalog/203190/"))
	})

	t.Run("parsePrice", func(t *testing.T) {
		cases := []struct {
			in   string
			want float64
			ok   bool
		}{
			{"983", 983, true},
			{"1 048", 1048, true},
			{"1 526", 1526, true},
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
