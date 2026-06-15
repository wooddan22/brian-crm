package main

import (
	"context"
	"log"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"salesdeal/server/internal/config"
	"salesdeal/server/internal/httpapi"
)

func main() {
	ctx := context.Background()
	cfg := config.FromEnv()
	deps := initialDependencies()

	if cfg.DatabaseURL != "" {
		db, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Fatal(err)
		}
		defer db.Close()

		deps, err = databaseDependencies(ctx, cfg, db)
		if err != nil {
			log.Fatal(err)
		}
	}

	router := httpapi.NewRouter(deps)

	log.Printf("sales deal API listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, router); err != nil {
		log.Fatal(err)
	}
}
