package httptransport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/0906TechConsult/backend/internal/service"
	httptransport "github.com/0906TechConsult/backend/internal/transport/http"
)

type okChecker struct{}

func (okChecker) Ping(_ context.Context) error { return nil }

func TestRouterHealthAndSecurityHeaders(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing X-Content-Type-Options security header")
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatal("expected CORS allow-origin header for allowed origin")
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID header")
	}
}

func TestRouterZeroErrorLogsOnClientValidationAndUnauthorized(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	// 1. Invalid inquiry payload -> 422
	badBody := strings.NewReader(`{"inquiry_type":"invalid","full_name":"A","email":"bad","message":"short"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inquiries", badBody)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Unauthenticated admin route -> 401
	adminReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/inquiries", nil)
	adminRec := httptest.NewRecorder()
	router.ServeHTTP(adminRec, adminReq)

	if adminRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", adminRec.Code)
	}

	// Ensure zero ERROR-level logs were emitted for expected 4xx responses
	for _, line := range strings.Split(strings.TrimSpace(logBuf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err == nil {
			if lvl, ok := entry["level"].(string); ok && lvl == "ERROR" {
				t.Fatalf("unexpected ERROR log on 4xx client response: %s", line)
			}
		}
	}
}

func TestRouterRBACEnforcement(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	now := time.Now().UTC()
	staffToken, err := security.SignJWT(cfg.Security.JWTSecret, security.Claims{
		Sub:  "staff-user-1",
		Role: "staff",
		Iat:  now.Unix(),
		Exp:  now.Add(5 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("sign staff jwt: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/services", strings.NewReader(`{"slug":"x","title":"y","summary":"z"}`))
	req.Header.Set("Authorization", "Bearer "+staffToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for staff role on admin-only endpoint, got %d", rec.Code)
	}

	// Invalid UUID on admin inquiry lookup must return 422 (never 500 or ERROR log)
	uuidReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/inquiries/not-a-uuid", nil)
	uuidReq.Header.Set("Authorization", "Bearer "+staffToken)
	uuidRec := httptest.NewRecorder()
	router.ServeHTTP(uuidRec, uuidReq)

	if uuidRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 Unprocessable Entity for invalid UUID, got %d", uuidRec.Code)
	}

	// Trailing JSON garbage must be rejected with 422
	trailingReq := httptest.NewRequest(http.MethodPost, "/api/v1/inquiries", strings.NewReader(`{"inquiry_type":"general"}{"extra":1}`))
	trailingRec := httptest.NewRecorder()
	router.ServeHTTP(trailingRec, trailingReq)

	if trailingRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for trailing JSON data, got %d", trailingRec.Code)
	}

	// Confirm zero ERROR logs across all negative security/validation cases
	for _, line := range strings.Split(strings.TrimSpace(logBuf.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err == nil {
			if lvl, ok := entry["level"].(string); ok && lvl == "ERROR" {
				t.Fatalf("unexpected ERROR log on 4xx client response: %s", line)
			}
		}
	}
}
