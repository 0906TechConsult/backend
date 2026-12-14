// Package main runs the 0906 Technologies background worker.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/infrastructure/mailer"
	"github.com/0906TechConsult/backend/internal/infrastructure/s3"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/0906TechConsult/backend/internal/worker"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker fatal error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := observability.NewLogger(cfg.Log.Level, cfg.Log.Format, cfg.App.Name+"-worker", cfg.App.Version, cfg.App.Env)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer pool.Close()

	s3Client, err := s3.NewClient(ctx, cfg.S3)
	if err != nil {
		return err
	}

	store := postgres.NewStore(pool)
	m := mailer.NewSMTPMailer(cfg.Email)
	runner := worker.NewRunner(cfg, store, m, s3Client, log)

	return runner.Start(ctx)
}
