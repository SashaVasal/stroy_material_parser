// Package cmd contains Cobra commands: one command per run mode.
package cmd

import (
	"database/sql"
	"os"

	_ "github.com/lib/pq"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	"github.com/SashaVasal/stroy_material_parser/pkg/config"
)

var cfg config.Config

var rootCmd = &cobra.Command{
	Use:   "github.com/SashaVasal/stroy_material_parser",
	Short: "Агрегатор стройматериалов Якутска: веб + сбор каталогов",
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
		cfg = config.Load()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		log.Fatal().Err(err).Msg("command failed")
	}
}

func openDB() *sql.DB {
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("open db")
	}
	if err := db.Ping(); err != nil {
		log.Fatal().Err(err).Msg("ping db")
	}
	return db
}
