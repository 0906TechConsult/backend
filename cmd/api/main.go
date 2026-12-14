// Package main runs the 0906 Technologies HTTP API server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/infrastructure/s3"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/0906TechConsult/backend/internal/repository/redis"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/0906TechConsult/backend/internal/service"
	httptransport "github.com/0906TechConsult/backend/internal/transport/http"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run HTTP readiness probe against local API server")
	flag.Parse()

	if *healthcheck {
		if err := runHealthcheck(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}

	if err := run(); err != nil {
		slog.Error("api fatal error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func runHealthcheck() error {
	portStr := os.Getenv("HTTP_PORT")
	if portStr == "" {
		portStr = "8080"
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid HTTP_PORT: %q", portStr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	healthURL := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/readyz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil) // #nosec G704 -- validated loopback port
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req) // #nosec G704 -- validated loopback port
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}
	return nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := observability.NewLogger(cfg.Log.Level, cfg.Log.Format, cfg.App.Name+"-api", cfg.App.Version, cfg.App.Env)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer pool.Close()

	store := postgres.NewStore(pool)

	if cfg.Bootstrap.AutoMigrate {
		if err := postgres.MigrateUp(ctx, pool, log); err != nil {
			return fmt.Errorf("auto-migrate: %w", err)
		}
	}
	if cfg.Bootstrap.SeedServices {
		if err := store.SeedDefaultServices(ctx); err != nil {
			return fmt.Errorf("seed default services: %w", err)
		}
		if err := store.SeedDefaultCMSContent(ctx); err != nil {
			return fmt.Errorf("seed default cms content: %w", err)
		}
	}
	if cfg.Bootstrap.AdminEmail != "" && cfg.Bootstrap.AdminPassword != "" {
		hash, err := security.HashPassword(cfg.Bootstrap.AdminPassword)
		if err != nil {
			return fmt.Errorf("hash bootstrap admin password: %w", err)
		}
		if err := store.EnsureBootstrapAdmin(ctx, cfg.Bootstrap.AdminEmail, cfg.Bootstrap.AdminName, hash); err != nil {
			return fmt.Errorf("bootstrap admin: %w", err)
		}
		log.Info("bootstrap admin verified", slog.String("email", cfg.Bootstrap.AdminEmail))
	}

	rdb, err := redis.NewClient(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	s3Client, err := s3.NewClient(ctx, cfg.S3)
	if err != nil {
		return err
	}
	if !cfg.App.IsProd() {
		if err := s3Client.EnsureBucket(ctx); err != nil {
			log.Warn("s3 bucket check skipped or failed", slog.String("error", err.Error()))
		}
	}

	appSvc := service.NewAppService(store, rdb, s3Client, cfg)
	handler := httptransport.NewHandler(appSvc, store, rdb, log, s3Client)
	router := httptransport.NewRouter(cfg, handler, rdb, log)

	srv := &http.Server{
		Addr:              cfg.HTTP.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server listening", slog.String("addr", cfg.HTTP.Addr()))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received, draining in-flight requests")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Error("graceful shutdown failed", slog.String("error", err.Error()))
			return err
		}
		log.Info("http server stopped cleanly")
		return nil
	case err := <-errCh:
		return err
	}
}
