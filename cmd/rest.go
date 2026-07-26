package cmd

import (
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

		catalogModule := catalogfactory.NewModule(catalogfactory.ModuleConfig{DB: db})

		// web -> catalog: the service satisfies the narrow ISearchPort.
		webModule := webfactory.NewModule(webfactory.ModuleConfig{
			SearchPort: catalogModule.Service,
		})

		api := e.Group("/api/v1")
		catalogModule.RegisterHTTPHandlers(api)
		webModule.RegisterHTTPHandlers(e)

		log.Info().Str("addr", cfg.HTTPAddr).Msg("listening")
		if err := e.Start(cfg.HTTPAddr); err != nil {
			log.Fatal().Err(err).Msg("server stopped")
		}
	},
}

func init() {
	rootCmd.AddCommand(restCmd)
}
