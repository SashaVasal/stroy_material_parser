package cmd

import (
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	catalogfactory "github.com/SashaVasal/stroy_material_parser/modules/catalog/factory"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	scraperfactory "github.com/SashaVasal/stroy_material_parser/modules/scraper/factory"
)

var (
	scrapeStore  string
	scrapeDryRun bool
)

// Sources of truth for the scraping run. Real sources are switched from
// SourceMock to their concrete kinds as parsers get implemented.
func sourceConfigs() []scraper.SourceConfig {
	return []scraper.SourceConfig{
		// metalltorg: разметка проверена 2026-07-26, разделы каталога
		// обнаруживаются автоматически; robots.txt: Crawl-delay 3.
		{Slug: "metalltorg", Kind: scraper.SourceBitrixHTML, BaseURL: "https://metalltorg.biz"},
		// {Slug: "skladremonta", Kind: scraper.SourceBitrixHTML, BaseURL: "https://yakutia.skladremonta.ru"},
		// {Slug: "sbiznes", Kind: scraper.SourceBitrixHTML, BaseURL: "https://ykt.sbiznes.ru"},
		// unicom + planeta-electro: единый JSON-API клиент (ГК «Венчур») — TODO
	}
}

var cronScrapeCmd = &cobra.Command{
	Use:   "cron-scrape",
	Short: "Собрать каталоги источников (ночной крон)",
	Run: func(cmd *cobra.Command, args []string) {
		db := openDB()
		defer db.Close()

		catalogModule := catalogfactory.NewModule(catalogfactory.ModuleConfig{DB: db})

		// scraper -> catalog: the service satisfies the narrow ICatalogPort.
		scraperModule, err := scraperfactory.NewModule(scraperfactory.ModuleConfig{
			CatalogPort: catalogModule.Service,
			Sources:     sourceConfigs(),
			RunParams:   scraper.RunParams{StoreSlug: scrapeStore, DryRun: scrapeDryRun},
		})
		if err != nil {
			log.Fatal().Err(err).Msg("build scraper module")
		}

		result, err := scraperModule.ScrapeJob.Execute()
		if err != nil {
			log.Fatal().Err(err).Msg("scrape run failed")
		}
		log.Info().Interface("result", result).Msg("scrape run finished")
	},
}

func init() {
	cronScrapeCmd.Flags().StringVar(&scrapeStore, "store", "", "собрать только один источник (slug)")
	cronScrapeCmd.Flags().BoolVar(&scrapeDryRun, "dry-run", false, "получить каталоги, но не писать в БД")
	rootCmd.AddCommand(cronScrapeCmd)
}
