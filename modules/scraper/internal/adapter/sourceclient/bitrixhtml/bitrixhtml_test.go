package bitrixhtml

import (
	"os"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixture is assembled from REAL data scraped from
// metalltorg.biz/catalog/krepezh/samorezy/ (2026-07-26): real names, prices,
// stock labels and URL structure, exact Aspro/Bitrix card nesting.
func loadFixture(t *testing.T) *goquery.Document {
	t.Helper()
	f, err := os.Open("testdata/metalltorg_samorezy_page1.html")
	require.NoError(t, err)
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	require.NoError(t, err)
	return doc
}

func TestParseListing(t *testing.T) {
	items, maxPage := ParseListing(loadFixture(t), "https://metalltorg.biz")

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
