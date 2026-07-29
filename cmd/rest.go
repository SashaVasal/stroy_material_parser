package cmd

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	catalogfactory "github.com/SashaVasal/stroy_material_parser/modules/catalog/factory"
	webfactory "github.com/SashaVasal/stroy_material_parser/modules/web/factory"
	"github.com/SashaVasal/stroy_material_parser/pkg/middlewares"
)

var restCmd = &cobra.Command{
	Use:   "rest",
	Short: "Запустить веб-интерфейс и REST API",
	Run: func(cmd *cobra.Command, args []string) {
		db := openDB()
		defer db.Close()

		e := echo.New()
		e.HideBanner = true
		e.HTTPErrorHandler = middlewares.ErrorHandler
		e.Use(echomw.Recover(), echomw.RequestID(), echomw.Gzip())
		// Server-side timeouts: without them a slow/stuck client ties up a
		// connection indefinitely.
		e.Server.ReadHeaderTimeout = 5 * time.Second
		e.Server.ReadTimeout = 15 * time.Second
		e.Server.WriteTimeout = 30 * time.Second
		e.Server.IdleTimeout = 60 * time.Second

		// Liveness/readiness probe for the container orchestrator: checks the
		// DB round-trips, not just that the process is up.
		e.GET("/health", func(c echo.Context) error {
			if err := db.PingContext(c.Request().Context()); err != nil {
				return c.String(http.StatusServiceUnavailable, "db unavailable")
			}
			return c.String(http.StatusOK, "ok")
		})

		catalogModule := catalogfactory.NewModule(catalogfactory.ModuleConfig{DB: db})

		// web -> catalog: the service satisfies the narrow ISearchPort.
		webModule := webfactory.NewModule(webfactory.ModuleConfig{
			SearchPort: catalogModule.Service,
		})

		api := e.Group("/api/v1")
		catalogModule.RegisterHTTPHandlers(api)
		webModule.RegisterHTTPHandlers(e)

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		go func() {
			log.Info().Str("addr", cfg.HTTPAddr).Msg("listening")
			if err := e.Start(cfg.HTTPAddr); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Fatal().Err(err).Msg("server stopped")
			}
		}()

		<-ctx.Done() // wait for SIGINT/SIGTERM, then drain in-flight requests
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := e.Shutdown(shutdownCtx); err != nil {
			log.Error().Err(err).Msg("graceful shutdown failed")
		}
		log.Info().Msg("server stopped")
	},
}

func init() {
	rootCmd.AddCommand(restCmd)
}
