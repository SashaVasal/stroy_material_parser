// Package factory wires the scraper module's dependencies together.
package factory

import (
	"fmt"

	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/cron"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/bitrixhtml"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/adapter/sourceclient/mocksource"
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
			clients = append(clients, bitrixhtml.New(sc.Slug, sc.BaseURL, bitrixhtml.Options{Sections: sc.Sections}))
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
