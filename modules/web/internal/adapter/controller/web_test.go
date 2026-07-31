package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
)

// stubPort satisfies ports.ISearchPort with fixed data.
type stubPort struct {
	items  []catalog.SearchItem
	stores []catalog.Store
	clicks *[]catalog.ClickParams
}

func (s stubPort) SearchProducts(catalog.SearchParams) ([]catalog.SearchItem, string, error) {
	return s.items, "30", nil
}
func (s stubPort) ListStores() ([]catalog.Store, error) { return s.stores, nil }
func (s stubPort) LogSearch(string, int) error          { return nil }
func (s stubPort) LogClick(p catalog.ClickParams) error {
	if s.clicks != nil {
		*s.clicks = append(*s.clicks, p)
	}
	return nil
}

func price(v float64) *float64 { return &v }

func sampleItems() []catalog.SearchItem {
	q := 20
	return []catalog.SearchItem{
		{Product: catalog.Product{RawName: "Саморез кровельный 4.8×29", Price: price(983), Unit: "уп", InStock: true, Quantity: &q, URL: "https://x/1", CategoryPath: "Крепёж / Саморезы"}, StoreName: "Металл Торг", StoreSlug: "metalltorg"},
		{Product: catalog.Product{RawName: "Саморез ГД 3.5×35", Price: price(210), Unit: "уп", InStock: false, URL: "https://x/2"}, StoreName: "Юником", StoreSlug: "unicom"},
	}
}

func newTestController() (*echo.Echo, *webController) {
	e := echo.New()
	c := NewWebController(e, stubPort{items: sampleItems(), stores: []catalog.Store{
		{Name: "Металл Торг", Slug: "metalltorg", ProductCount: 10890, SiteURL: "https://metalltorg.biz", Address: "г. Якутск", Hours: "Пн–Пт 9–18", ScrapeOK: true, ScrapedAt: ptrTime()},
	}})
	return e, c
}

func ptrTime() *time.Time { t := time.Unix(1_770_000_000, 0); return &t }

func do(t *testing.T, e *echo.Echo, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// The core value: templates must parse (NewWebController uses template.Must)
// and every page/fragment must render without a template error after the flat
// results redesign.
func TestPagesRender(t *testing.T) {
	e, _ := newTestController()

	t.Run("index", func(t *testing.T) {
		rec := do(t, e, "/", nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "СтройПоиск")
		assert.Contains(t, body, "id=\"results\"")
		assert.Contains(t, body, "Металл Торг", "stores strip rendered")
	})

	t.Run("search full page — flat list with store per row", func(t *testing.T) {
		rec := do(t, e, "/search?q=саморез", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "Саморез кровельный 4.8×29")
		assert.Contains(t, body, "item__store", "each row shows its store")
		assert.Contains(t, body, "Найдено")
		assert.Contains(t, body, "Показать ещё", "next cursor -> more button")
	})

	t.Run("search htmx fragment — only results, no full page", func(t *testing.T) {
		rec := do(t, e, "/search?q=саморез", map[string]string{"HX-Request": "true"})
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "class=\"items\"")
		assert.NotContains(t, body, "<html", "fragment must not include the full page")
	})

	t.Run("stores page", func(t *testing.T) {
		rec := do(t, e, "/stores", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "store-card")
		assert.Contains(t, body, "Пн–Пт 9–18", "hours rendered")
	})
}

func TestClickBeaconLogged(t *testing.T) {
	var clicks []catalog.ClickParams
	e := echo.New()
	NewWebController(e, stubPort{clicks: &clicks})

	form := "url=https://x/1&store=metalltorg&name=Саморез&q=саморез"
	req := httptest.NewRequest(http.MethodPost, "/click", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Len(t, clicks, 1)
	assert.Equal(t, "https://x/1", clicks[0].URL)
	assert.Equal(t, "metalltorg", clicks[0].StoreSlug)
	assert.Equal(t, "саморез", clicks[0].Query)
	assert.Equal(t, "Саморез", clicks[0].ProductName)
}

func TestResultsHaveClickData(t *testing.T) {
	e, _ := newTestController()
	rec := do(t, e, "/search?q=саморез", nil)
	assert.Contains(t, rec.Body.String(), `data-store="metalltorg"`, "result links carry click metadata")
}

func TestEmptyResults(t *testing.T) {
	e := echo.New()
	NewWebController(e, stubPort{items: nil, stores: nil})
	rec := do(t, e, "/search?q=неттакого", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Ничего не нашли")
}

func TestFragmentIsPreloadedTemplate(t *testing.T) {
	// guard: the results fragment references $.Query (root scope) inside range
	e, _ := newTestController()
	rec := do(t, e, "/search?q=саморез", map[string]string{"HX-Request": "true"})
	assert.NotContains(t, strings.ToLower(rec.Body.String()), "error", "no template exec error leaked")
}
