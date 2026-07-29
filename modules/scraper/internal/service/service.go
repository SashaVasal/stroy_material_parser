// Package service is the hexagon core of the scraper module.
package service

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper/internal/ports"
)

type ScraperService struct {
	catalogPort ports.ICatalogPort
	sources     map[string]ports.ISourceClient
}

func NewScraperService(catalogPort ports.ICatalogPort, sources []ports.ISourceClient) (service *ScraperService) {
	m := make(map[string]ports.ISourceClient, len(sources))
	for _, s := range sources {
		m[s.StoreSlug()] = s
	}
	return &ScraperService{catalogPort: catalogPort, sources: m}
}

func (s *ScraperService) Run(ctx context.Context, params scraper.RunParams) (result []scraper.SourceResult, err error) {
	targets := s.sources
	if params.StoreSlug != "" {
		src, ok := s.sources[params.StoreSlug]
		if !ok {
			return nil, fmt.Errorf("unknown source: %s", params.StoreSlug)
		}
		targets = map[string]ports.ISourceClient{params.StoreSlug: src}
	}

	// Sources run in parallel: each client crawls its OWN host with its own
	// politeness delay, so concurrency across stores adds no per-site load.
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for slug, src := range targets {
		wg.Add(1)
		go func(slug string, src ports.ISourceClient) {
			defer wg.Done()
			res := s.scrapeOne(ctx, slug, src, params.DryRun)
			mu.Lock()
			result = append(result, res)
			mu.Unlock()
		}(slug, src)
	}
	wg.Wait()

	sort.Slice(result, func(i, j int) bool { return result[i].StoreSlug < result[j].StoreSlug })
	return result, nil
}

func (s *ScraperService) scrapeOne(ctx context.Context, slug string, src ports.ISourceClient, dryRun bool) scraper.SourceResult {
	res := scraper.SourceResult{StoreSlug: slug, DryRun: dryRun}

	products, fetchErr := src.FetchCatalog(ctx)
	if fetchErr != nil {
		// A failed source must not affect others: yesterday's data stays. Flag
		// the failure in the DB so a persistently broken source is visible on
		// the stores page, not just in the logs (skip in dry-run).
		res.Err = fetchErr.Error()
		log.Error().Err(fetchErr).Str("store", slug).Msg("scrape failed, keeping previous data")
		if !dryRun {
			if markErr := s.catalogPort.MarkScrapeFailed(ctx, slug); markErr != nil {
				log.Error().Err(markErr).Str("store", slug).Msg("could not flag scrape failure")
			}
		}
		return res
	}
	res.Count = len(products)

	// Catalog-drift alert: compare against the store's CURRENT DB size (the
	// previous run). Reading from the DB — not process memory — is what makes
	// the check work under the one-shot cron process.
	if prev, cErr := s.catalogPort.StoreProductCount(ctx, slug); cErr != nil {
		log.Warn().Err(cErr).Str("store", slug).Msg("could not read previous count for drift check")
	} else if prev > 0 {
		drift := float64(len(products)-prev) / float64(prev)
		if drift > 0.3 || drift < -0.3 {
			// Markup probably changed — alert loudly but still proceed.
			log.Warn().Str("store", slug).Int("prev", prev).Int("now", len(products)).
				Msg("catalog size drifted >30%: check the parser selectors")
		}
	}

	if dryRun {
		log.Info().Str("store", slug).Int("count", len(products)).Msg("dry-run: skipping write")
		return res
	}

	count, repErr := s.catalogPort.ReplaceStoreCatalog(ctx, slug, products)
	if repErr != nil {
		res.Err = repErr.Error()
		log.Error().Err(repErr).Str("store", slug).Msg("catalog replace failed")
	} else {
		res.Count = count
		log.Info().Str("store", slug).Int("count", count).Msg("catalog replaced")
	}
	return res
}
