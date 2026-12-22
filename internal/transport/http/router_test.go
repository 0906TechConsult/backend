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
	"github.com/google/uuid"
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

func TestPresignUploadWithoutS3Returns503(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	body := strings.NewReader(`{"filename":"deck.pdf","content_type":"application/pdf","size_bytes":1024}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/presign", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d (%s)", rec.Code, rec.Body.String())
	}

	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Error.Code != "UPLOADS_UNAVAILABLE" {
		t.Fatalf("expected UPLOADS_UNAVAILABLE, got %q", env.Error.Code)
	}
}

func TestAdminUpdateUserPreventsSelfLockout(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	adminID := uuid.NewString()
	now := time.Now().UTC()
	adminToken, err := security.SignJWT(cfg.Security.JWTSecret, security.Claims{
		Sub:  adminID,
		Role: "admin",
		Iat:  now.Unix(),
		Exp:  now.Add(5 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("sign admin jwt: %v", err)
	}

	// 1. Self-deactivation must be rejected with 422
	req1 := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+adminID, strings.NewReader(`{"role":"admin","is_active":false}`))
	req1.Header.Set("Authorization", "Bearer "+adminToken)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on self-deactivation, got %d (%s)", rec1.Code, rec1.Body.String())
	}

	// 2. Self-demotion must be rejected with 422
	req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/users/"+adminID, strings.NewReader(`{"role":"staff","is_active":true}`))
	req2.Header.Set("Authorization", "Bearer "+adminToken)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on self-demotion, got %d (%s)", rec2.Code, rec2.Body.String())
	}
}

func TestChatStrictJSONAndEmptyBodyLogout(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	// 1. Unknown JSON field on chat message must be rejected with 422
	badChatReq := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages", strings.NewReader(`{"visitor_token":"tok","body":"hi","evil":true}`))
	badChatRec := httptest.NewRecorder()
	router.ServeHTTP(badChatRec, badChatReq)
	if badChatRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for unknown field in chat message, got %d", badChatRec.Code)
	}

	// 2. Empty-body logout with valid Bearer JWT must succeed (200 OK)
	now := time.Now().UTC()
	tok, err := security.SignJWT(cfg.Security.JWTSecret, security.Claims{
		Sub:  uuid.NewString(),
		Role: "admin",
		JTI:  uuid.NewString(),
		Iat:  now.Unix(),
		Exp:  now.Add(5 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.Header.Set("Authorization", "Bearer "+tok)
	logoutRec := httptest.NewRecorder()
	router.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on empty-body logout, got %d (%s)", logoutRec.Code, logoutRec.Body.String())
	}
}

func TestMonitorAndPaymentWebhooksRejectInvalidSignatures(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config load: %v", err)
	}

	var logBuf bytes.Buffer
	log := observability.NewLoggerWithWriter(&logBuf, "info", "json", "0906-test", "0.1.0", "test")
	svc := service.NewAppService(nil, nil, nil, cfg)
	h := httptransport.NewHandler(svc, okChecker{}, okChecker{}, log)
	router := httptransport.NewRouter(cfg, h, nil, log)

	for _, path := range []string{
		"/api/v1/internal/monitor/events",
		"/api/v1/webhooks/paystack",
		"/api/v1/webhooks/stripe",
	} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on %s without signature, got %d", path, rec.Code)
		}
	}
}
