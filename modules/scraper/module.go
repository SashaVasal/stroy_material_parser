package scraper

import "context"

// CronAdapter is the contract for scheduled jobs (inbound adapter).
type CronAdapter interface {
	Execute(ctx context.Context) (interface{}, error)
}

// Module is the deployable unit of this bounded context.
// The scraper has no HTTP surface — only the service and cron adapters.
type Module struct {
	Service   IScraperService
	ScrapeJob CronAdapter
}
