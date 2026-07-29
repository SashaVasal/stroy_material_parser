// Package cron contains inbound scheduled-job adapters of the scraper module.
package cron

import (
	"context"

	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
)

// ScrapeJob implements the module CronAdapter contract.
type ScrapeJob struct {
	service scraper.IScraperService
	params  scraper.RunParams
}

func NewScrapeJob(service scraper.IScraperService, params scraper.RunParams) *ScrapeJob {
	return &ScrapeJob{service: service, params: params}
}

func (j *ScrapeJob) Execute(ctx context.Context) (interface{}, error) {
	return j.service.Run(ctx, j.params)
}
