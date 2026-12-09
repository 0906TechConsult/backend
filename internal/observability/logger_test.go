package observability_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/0906TechConsult/backend/internal/observability"
)

func TestLoggerRedactsSensitiveFields(t *testing.T) {
	var buf bytes.Buffer
	log := observability.NewLoggerWithWriter(&buf, "info", "json", "0906-test", "0.1.0", "test")

	log.Info("auth_attempt",
		slog.String("email", "founder@example.com"),
		slog.String("password", "my-secret-password"),
		slog.String("token", "eyJhbGciOiJIUzI1NiJ9"),
	)

	out := buf.String()
	if strings.Contains(out, "my-secret-password") || strings.Contains(out, "eyJhbGciOiJIUzI1NiJ9") {
		t.Fatalf("expected sensitive values to be redacted, got: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] marker in log output: %s", out)
	}
}
