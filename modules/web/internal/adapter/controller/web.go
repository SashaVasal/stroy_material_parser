// Package controller is the HTML inbound adapter of the web module.
// Handlers only bind view params -> call the search port -> render templates.
package controller

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/web/internal/ports"
)

//go:embed templates/* static/*
var assets embed.FS

type webController struct {
	search ports.ISearchPort
	pages  map[string]*template.Template
	frag   *template.Template
}

func NewWebController(e *echo.Echo, search ports.ISearchPort) *webController {
	funcs := template.FuncMap{
		"price": func(p *float64) string {
			if p == nil {
				return "—"
			}
			if *p == float64(int64(*p)) {
				return fmt.Sprintf("%.0f ₽", *p)
			}
			return fmt.Sprintf("%.2f ₽", *p)
		},
	}
	parse := func(files ...string) *template.Template {
		all := append([]string{"templates/base.html", "templates/results.html"}, files...)
		return template.Must(template.New("base.html").Funcs(funcs).ParseFS(assets, all...))
	}

	c := &webController{
		search: search,
		pages: map[string]*template.Template{
			"index":  parse("templates/index.html"),
			"stores": parse("templates/stores.html"),
		},
		frag: template.Must(template.New("results").Funcs(funcs).ParseFS(assets, "templates/results.html")),
	}

	staticFS, _ := fs.Sub(assets, "static")
	e.StaticFS("/static", staticFS)

	e.GET("/", c.Index)
	e.GET("/search", c.Search)
	e.GET("/stores", c.Stores)
	e.POST("/click", c.Click)
	return c
}

// viewModel is the DTO of this adapter: templates never see raw domain guts
// beyond what they need.
type searchView struct {
	Query       string
	InStockOnly bool
	Sort        string
	Items       []catalog.SearchItem
	Total       int
	NextCursor  string
	Stores      []catalog.Store
}

func (c *webController) Index(ctx echo.Context) error {
	stores, err := c.search.ListStores()
	if err != nil {
		return err
	}
	return c.render(ctx, "index", searchView{Stores: stores, Sort: catalog.SortRelevance})
}

func (c *webController) Search(ctx echo.Context) error {
	view := searchView{
		Query:       strings.TrimSpace(ctx.QueryParam("q")),
		InStockOnly: ctx.QueryParam("in_stock") == "1",
		Sort:        ctx.QueryParam("sort"),
	}

	if view.Query != "" {
		params := catalog.SearchParams{
			Query:       view.Query,
			InStockOnly: view.InStockOnly,
			Sort:        view.Sort,
			Cursor:      ctx.QueryParam("cursor"),
			Limit:       30,
		}
		if s := ctx.QueryParam("stores"); s != "" {
			params.StoreSlugs = strings.Split(s, ",")
		}

		items, nextCursor, err := c.search.SearchProducts(params)
		if err != nil {
			return err
		}
		_ = c.search.LogSearch(view.Query, len(items))
		view.Total = len(items)
		view.NextCursor = nextCursor
		view.Items = items
	}

	// htmx request -> only the results fragment; full request -> whole page.
	if ctx.Request().Header.Get("HX-Request") == "true" {
		return c.renderFragment(ctx, view)
	}
	stores, err := c.search.ListStores()
	if err != nil {
		return err
	}
	view.Stores = stores
	return c.render(ctx, "index", view)
}

func (c *webController) Stores(ctx echo.Context) error {
	stores, err := c.search.ListStores()
	if err != nil {
		return err
	}
	return c.render(ctx, "stores", searchView{Stores: stores})
}

// Click records a result-click sent by the page's beacon (navigator.sendBeacon
// on opening a product). It only logs, never redirects, so there is no
// open-redirect surface. Always answers 204 — analytics must never disrupt UX.
func (c *webController) Click(ctx echo.Context) error {
	_ = c.search.LogClick(catalog.ClickParams{
		Query:       ctx.FormValue("q"),
		StoreSlug:   ctx.FormValue("store"),
		ProductName: ctx.FormValue("name"),
		URL:         ctx.FormValue("url"),
	})
	return ctx.NoContent(http.StatusNoContent)
}

func (c *webController) render(ctx echo.Context, page string, view searchView) error {
	return renderTemplate(ctx, c.pages[page], "base.html", view)
}

func (c *webController) renderFragment(ctx echo.Context, view searchView) error {
	return renderTemplate(ctx, c.frag, "results", view)
}

// renderTemplate buffers the render FIRST, then writes: a template error is
// returned to the central ErrorHandler as a clean 500 instead of a 200 with a
// truncated body (WriteHeader(200) can't be taken back once the render fails
// halfway through).
func renderTemplate(ctx echo.Context, t *template.Template, name string, view searchView) error {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, view); err != nil {
		return err
	}
	return ctx.HTMLBlob(http.StatusOK, buf.Bytes())
}
