package httptransport

import (
	"log/slog"
	"net/http"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/repository/redis"
	"github.com/go-chi/chi/v5"
)

// NewRouter wires all middleware, public endpoints, and RBAC-protected admin routes.
func NewRouter(cfg *config.Config, h *Handler, rdb *redis.Client, log *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(RequestIDMiddleware)
	r.Use(RecoverMiddleware(log))
	r.Use(SecurityHeadersMiddleware(cfg.App.IsProd()))
	r.Use(CORSMiddleware(cfg.HTTP.AllowedOrigins))
	r.Use(AccessLogMiddleware(log))

	// Liveness & Readiness Probes
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)

	r.Route("/api/v1", func(v1 chi.Router) {
		// Public catalog
		v1.Get("/services", h.ListServices)

		// Public investor / founder / enterprise outreach (rate limited)
		v1.With(RateLimitMiddleware(rdb, log, "inquiry", cfg.Rate.InquiryRPM)).
			Post("/inquiries", h.SubmitInquiry)

		// Presigned S3 upload (rate limited)
		v1.With(RateLimitMiddleware(rdb, log, "upload", cfg.Rate.InquiryRPM)).
			Post("/uploads/presign", h.PresignUpload)

		// Authentication
		v1.Route("/auth", func(auth chi.Router) {
			auth.With(RateLimitMiddleware(rdb, log, "auth", cfg.Rate.AuthRPM)).
				Post("/login", h.Login)
			auth.Post("/refresh", h.Refresh)
			auth.Post("/logout", h.Logout)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, log)).
				Get("/me", h.AuthMe)
		})

		// Protected Admin / Staff / Partner Portal
		v1.Route("/admin", func(admin chi.Router) {
			admin.Use(AuthMiddleware(cfg.Security.JWTSecret, log, domain.RoleAdmin, domain.RoleStaff, domain.RolePartner))
			admin.Get("/inquiries", h.AdminListInquiries)
			admin.Get("/inquiries/{id}", h.AdminGetInquiry)
			admin.Patch("/inquiries/{id}/status", h.AdminUpdateInquiryStatus)
			admin.Get("/attachments/{id}/download", h.AdminGetAttachmentURL)
			admin.Get("/services", h.AdminListServices)
			admin.Get("/audit-logs", h.AdminListAuditLogs)

			// Strict Admin-only mutations
			admin.Group(func(strict chi.Router) {
				strict.Use(AuthMiddleware(cfg.Security.JWTSecret, log, domain.RoleAdmin))
				strict.Post("/services", h.AdminCreateService)
				strict.Patch("/services/{id}", h.AdminUpdateService)
				strict.Delete("/services/{id}", h.AdminDeleteService)
				strict.Get("/users", h.AdminListUsers)
				strict.Post("/users", h.AdminCreateUser)
			})
		})
	})

	return r
}
