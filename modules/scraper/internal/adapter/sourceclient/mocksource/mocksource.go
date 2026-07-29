// Package mocksource is a demo ISourceClient: returns a fixed catalog so the
// full vertical slice (scrape -> normalize -> DB -> search -> web) works
// before any real parser is written.
package mocksource

import (
	"context"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

type client struct{ slug string }

func New(slug string) ports.ISourceClient { return &client{slug: slug} }

func (c *client) StoreSlug() string { return c.slug }

func (c *client) FetchCatalog(_ context.Context) ([]catalog.Product, error) {
	f := func(v float64) *float64 { return &v }
	return []catalog.Product{
		{ExternalID: "d-1", RawName: "Саморез ГД 3,5х35 (уп.200шт)", Price: f(210), Unit: "уп", InStock: true, URL: "https://example.com/1", CategoryPath: "Крепёж / Саморезы"},
		{ExternalID: "d-2", RawName: "Саморез гипсокартон-дерево 3.5*51 мм", Price: f(2.9), Unit: "шт", InStock: true, URL: "https://example.com/2", CategoryPath: "Крепёж / Саморезы"},
		{ExternalID: "d-3", RawName: "Гипсокартон КНАУФ 12,5 мм 1200х2500", Price: f(590), Unit: "лист", InStock: true, URL: "https://example.com/3", CategoryPath: "Строительные материалы / Гипсокартон"},
		{ExternalID: "d-4", RawName: "Доска обрезная 50х150х6000 ест.влажности", Price: f(1250), Unit: "шт", InStock: false, URL: "https://example.com/4", CategoryPath: "Пиломатериал"},
		{ExternalID: "d-5", RawName: "Утеплитель ИЗОВЕР Теплый Дом 50мм", Price: f(1890), Unit: "уп", InStock: true, URL: "https://example.com/5", CategoryPath: "Теплоизоляция"},
		{ExternalID: "d-6", RawName: "Дюбель-гвоздь 6х40 потай (уп.100шт)", Price: f(180), Unit: "уп", InStock: true, URL: "https://example.com/6", CategoryPath: "Крепёж"},
	}, nil
}
