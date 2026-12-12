package httptransport_test

import (
	"bytes"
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
