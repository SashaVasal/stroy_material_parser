package cmd

import (
	"context"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	catalogfactory "github.com/SashaVasal/stroy_material_parser/modules/catalog/factory"
	"github.com/SashaVasal/stroy_material_parser/modules/scraper"
	scraperfactory "github.com/SashaVasal/stroy_material_parser/modules/scraper/factory"
)

var (
	scrapeStore    string
	scrapeDryRun   bool
	scrapeSchedule string // HH:MM for daemon mode; empty = run once and exit
	scrapeTimeout  time.Duration
)

// Sources of truth for the scraping run. Real sources are switched from
// SourceMock to their concrete kinds as parsers get implemented.
func sourceConfigs() []scraper.SourceConfig {
	return []scraper.SourceConfig{
		// metalltorg: разметка проверена 2026-07-26, разделы каталога
		// обнаруживаются автоматически; robots.txt: Crawl-delay 3.
		{Slug: "metalltorg", Kind: scraper.SourceBitrixHTML, BaseURL: "https://metalltorg.biz"},
		// skladremonta: битрикс, шаблон «capitalim» (2026-07-26). /catalog/
		// редиректит на главную — разделы обнаруживаются по её ссылкам.
		{Slug: "skladremonta", Kind: scraper.SourceBitrixHTML, BaseURL: "https://yakutia.skladremonta.ru", Template: "capitalim"},
		// vtt: битрикс, Аспро Максимум — карточки совпадают с профилем
		// aspro (проверено на живой странице 2026-07-26).
		{Slug: "vtt", Kind: scraper.SourceBitrixHTML, BaseURL: "https://vtt14.ru"},
		// sbiznes: удалён (миграция 20260729000002) — региональный каталог
		// ykt.sbiznes.ru пуст (класс no_goods; проверено 2026-07-26).
		// unicom + planeta: общий JSON-API ГК «Венчур» (2026-07-28): оба
		// сайта отдают ОДИН каталог и цены, различается только код shop.
		{Slug: "unicom", Kind: scraper.SourceVentureAPI, BaseURL: "https://unicom-ykt.ru", Shop: "uc"},
		{Slug: "planeta", Kind: scraper.SourceVentureAPI, BaseURL: "https://planeta-electro.com", Shop: "pe"},
		// stroycity: старый Tilda-домен stroycity-ykt.ru мёртв; актуальный
		// stroysiti-ykt.ru — WooCommerce с открытым Store API (2026-07-29).
		{Slug: "stroycity", Kind: scraper.SourceWooStore, BaseURL: "https://stroysiti-ykt.ru"},
		// elektrosnab: движок uniSiter, каталог server-rendered, schema.org
		// микроразметка; robots.txt Crawl-delay 5 (2026-07-29).
		{Slug: "elektrosnab", Kind: scraper.SourceUniSiter, BaseURL: "https://xn----7sbdozdabujvnffip1nxb.xn--p1ai"},
		// galereya: якутия.галереяпола.рф, OpenCart с SEO-URL; листинги без
		// остатков (нарезка) — наличие считается true (2026-07-29).
		{Slug: "galereya", Kind: scraper.SourceOpenCartHTML, BaseURL: "https://xn--h1adyd2de.xn--80aahja8acxii0o.xn--p1ai"},
		// santot: Megagroup CMS.S3, JSON API (POST {"action":"init"} на URL
		// категории) отдаёт весь раздел без пагинации; наличия/единиц в API
		// нет — InStock эвристический (2026-07-29).
		{Slug: "santot", Kind: scraper.SourceCMS3API, BaseURL: "https://sant-ot.ru"},
		// sibnord («Синборд» = ООО «СибНорд»): 1С-Битрикс, шаблон Aspro Premier;
		// цена в .price__new-val, остаток в data-max, id — slug из URL (2026-07-30).
		{Slug: "sibnord", Kind: scraper.SourceBitrixHTML, BaseURL: "https://sibnord.ru", Template: "aspro_premier"},
		// intehstroy (ЗАО «Интехстрой»): React SPA + Django REST API на
		// api.its96.ru; наличия в API нет — InStock по цене (2026-07-30).
		{Slug: "intehstroy", Kind: scraper.SourceIts96API, BaseURL: "https://api.its96.ru"},
		// kosmos (ООО «Современный дом»): Tilda Store; каталог-сетка на JS, обход
		// через sitemap-store.xml + серверные карточки /tproduct/ (2026-07-30).
		{Slug: "kosmos", Kind: scraper.SourceTildaStore, BaseURL: "https://kosmos-ykt.ru"},
	}
}

var cronScrapeCmd = &cobra.Command{
	Use:   "cron-scrape",
	Short: "Собрать каталоги источников (ночной крон)",
	Run: func(cmd *cobra.Command, args []string) {
		// SIGINT/SIGTERM cancels the run (and the in-flight HTTP crawl of every
		// source) so `docker stop` doesn't leave a half-collected catalog.
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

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

		if scrapeSchedule == "" {
			runScrapeOnce(ctx, scraperModule) // one-shot (default)
			return
		}
		runScrapeDaemon(ctx, scraperModule) // long-running nightly scheduler
	},
}

// runScrapeOnce executes a single bounded scrape run.
func runScrapeOnce(ctx context.Context, m *scraper.Module) {
	if scrapeTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, scrapeTimeout)
		defer cancel()
	}
	result, err := m.ScrapeJob.Execute(ctx)
	if err != nil {
		log.Error().Err(err).Msg("scrape run failed")
		return
	}
	log.Info().Interface("result", result).Msg("scrape run finished")
}

// runScrapeDaemon runs the scrape every day at scrapeSchedule (HH:MM, server
// local time) until the process is signalled — so the prod deployment has a
// self-contained scheduler instead of relying on an external cron.
func runScrapeDaemon(ctx context.Context, m *scraper.Module) {
	for {
		wait, err := untilNext(scrapeSchedule)
		if err != nil {
			log.Fatal().Err(err).Str("schedule", scrapeSchedule).Msg("invalid --schedule (want HH:MM)")
		}
		log.Info().Dur("in", wait).Str("at", scrapeSchedule).Msg("next scrape scheduled")
		select {
		case <-ctx.Done():
			log.Info().Msg("scheduler stopped")
			return
		case <-time.After(wait):
			runScrapeOnce(ctx, m)
		}
	}
}

// untilNext returns the duration from now to the next occurrence of the
// "HH:MM" wall-clock time in the server's local zone.
func untilNext(hhmm string) (time.Duration, error) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next.Sub(now), nil
}

func init() {
	cronScrapeCmd.Flags().StringVar(&scrapeStore, "store", "", "собрать только один источник (slug)")
	cronScrapeCmd.Flags().BoolVar(&scrapeDryRun, "dry-run", false, "получить каталоги, но не писать в БД")
	cronScrapeCmd.Flags().StringVar(&scrapeSchedule, "schedule", "", "режим демона: запускать каждый день в HH:MM (пусто = один прогон)")
	cronScrapeCmd.Flags().DurationVar(&scrapeTimeout, "timeout", 3*time.Hour, "макс. длительность одного прогона (0 = без лимита)")
	rootCmd.AddCommand(cronScrapeCmd)
}
