package config_test

import (
	"testing"

	"github.com/0906TechConsult/backend/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("expected default config to load cleanly, got error: %v", err)
	}
	if cfg.HTTP.Port != 8080 {
		t.Fatalf("expected default port 8080, got %d", cfg.HTTP.Port)
	}
}

func TestValidateProdRejectsWeakDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("JWT_SECRET", "dev-only-jwt-secret-change-me-32chars")

	if _, err := config.Load(); err == nil {
		t.Fatal("expected production config validation to fail with dev defaults")
	}
}
