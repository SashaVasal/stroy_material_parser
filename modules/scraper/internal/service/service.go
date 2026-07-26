// Package service is the hexagon core of the scraper module.
package service

import (
	"fmt"

	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

type ScraperService struct {
	catalogPort ports.ICatalogPort
	sources     map[string]ports.ISourceClient
	lastCounts  map[string]int // previous run sizes for the ±30% drift alert
}

func NewScraperService(catalogPort ports.ICatalogPort, sources []ports.ISourceClient) (service *ScraperService) {
	m := make(map[string]ports.ISourceClient, len(sources))
	for _, s := range sources {
		m[s.StoreSlug()] = s
	}
	return &ScraperService{catalogPort: catalogPort, sources: m, lastCounts: map[string]int{}}
}

func (s *ScraperService) Run(params scraper.RunParams) (result []scraper.SourceResult, err error) {
	targets := s.sources
	if params.StoreSlug != "" {
		src, ok := s.sources[params.StoreSlug]
		if !ok {
			return nil, fmt.Errorf("unknown source: %s", params.StoreSlug)
		}
		targets = map[string]ports.ISourceClient{params.StoreSlug: src}
	}

	for slug, src := range targets {
		res := scraper.SourceResult{StoreSlug: slug, DryRun: params.DryRun}

		products, fetchErr := src.FetchCatalog()
		if fetchErr != nil {
			// A failed source must not affect others: yesterday's data stays.
			res.Err = fetchErr.Error()
			log.Error().Err(fetchErr).Str("store", slug).Msg("scrape failed, keeping previous data")
			result = append(result, res)
			continue
		}
		res.Count = len(products)

		if prev, ok := s.lastCounts[slug]; ok && prev > 0 {
			drift := float64(len(products)-prev) / float64(prev)
			if drift > 0.3 || drift < -0.3 {
				// Markup probably changed — alert loudly but still proceed.
				log.Warn().Str("store", slug).Int("prev", prev).Int("now", len(products)).
					Msg("catalog size drifted >30%: check the parser selectors")
			}
		}
		s.lastCounts[slug] = len(products)

		if params.DryRun {
			log.Info().Str("store", slug).Int("count", len(products)).Msg("dry-run: skipping write")
			result = append(result, res)
			continue
		}

		count, repErr := s.catalogPort.ReplaceStoreCatalog(slug, products)
		if repErr != nil {
			res.Err = repErr.Error()
			log.Error().Err(repErr).Str("store", slug).Msg("catalog replace failed")
		} else {
			res.Count = count
			log.Info().Str("store", slug).Int("count", count).Msg("catalog replaced")
		}
		result = append(result, res)
	}
	return result, nil
}
