// Package main runs database schema migrations for 0906 Technologies.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
)

func main() {
	direction := flag.String("direction", "up", "migration direction: up or down")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", slog.String("error", err.Error()))
		os.Exit(1)
	}

	log := observability.NewLogger(cfg.Log.Level, cfg.Log.Format, cfg.App.Name+"-migrate", cfg.App.Version, cfg.App.Env)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, cfg.DB)
	if err != nil {
		log.Error("connect postgres", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	switch *direction {
	case "up":
		err = postgres.MigrateUp(ctx, pool, log)
	case "down":
		err = postgres.MigrateDown(ctx, pool, log)
	default:
		log.Error("invalid migration direction", slog.String("direction", *direction))
		os.Exit(1)
	}

	if err != nil {
		log.Error("migration failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
}
