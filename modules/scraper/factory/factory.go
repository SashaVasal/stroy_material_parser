// Package factory wires the scraper module's dependencies together.
package factory

import (
	"fmt"

	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/cron"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/bitrixhtml"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/cms3api"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/its96api"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/mocksource"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/opencarthtml"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/tildastore"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/unisiter"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/ventureapi"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/woostore"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/service"
)

// ModuleConfig lists ALL external dependencies. The inter-module dep comes in
// as a port, injected by the caller (cmd/), never constructed here.
type ModuleConfig struct {
	CatalogPort ports.ICatalogPort
	Sources     []scraper.SourceConfig
	RunParams   scraper.RunParams
}

func NewModule(config ModuleConfig) (*scraper.Module, error) {
	clients := make([]ports.ISourceClient, 0, len(config.Sources))
	for _, sc := range config.Sources {
		switch sc.Kind {
		case scraper.SourceMock:
			clients = append(clients, mocksource.New(sc.Slug))
		case scraper.SourceBitrixHTML:
			profile, ok := bitrixhtml.Profiles[sc.Template]
			if !ok {
				return nil, fmt.Errorf("unknown bitrix_html template %q for %s", sc.Template, sc.Slug)
			}
			clients = append(clients, bitrixhtml.New(sc.Slug, sc.BaseURL, bitrixhtml.Options{Sections: sc.Sections, Profile: profile}))
		case scraper.SourceVentureAPI:
			if sc.Shop == "" {
				return nil, fmt.Errorf("venture_api source %s requires a Shop code", sc.Slug)
			}
			clients = append(clients, ventureapi.New(sc.Slug, sc.BaseURL, sc.Shop, ventureapi.Options{}))
		case scraper.SourceWooStore:
			clients = append(clients, woostore.New(sc.Slug, sc.BaseURL, woostore.Options{}))
		case scraper.SourceUniSiter:
			clients = append(clients, unisiter.New(sc.Slug, sc.BaseURL, unisiter.Options{Sections: sc.Sections}))
		case scraper.SourceOpenCartHTML:
			clients = append(clients, opencarthtml.New(sc.Slug, sc.BaseURL, opencarthtml.Options{Sections: sc.Sections}))
		case scraper.SourceCMS3API:
			clients = append(clients, cms3api.New(sc.Slug, sc.BaseURL, cms3api.Options{Sections: sc.Sections}))
		case scraper.SourceIts96API:
			clients = append(clients, its96api.New(sc.Slug, sc.BaseURL, its96api.Options{}))
		case scraper.SourceTildaStore:
			clients = append(clients, tildastore.New(sc.Slug, sc.BaseURL, tildastore.Options{}))
		default:
			return nil, fmt.Errorf("unknown source kind %q for %s", sc.Kind, sc.Slug)
		}
	}

	svc := service.NewScraperService(config.CatalogPort, clients)
	return &scraper.Module{
		Service:   svc,
		ScrapeJob: cron.NewScrapeJob(svc, config.RunParams),
	}, nil
}
