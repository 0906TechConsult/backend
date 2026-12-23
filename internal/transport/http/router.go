// Package httptransport wires HTTP routes, middleware, and JSON handlers.
package httptransport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/repository/redis"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
)

// NewRouter wires all middleware, public endpoints, and RBAC-protected admin routes.
func NewRouter(cfg *config.Config, h *Handler, rdb *redis.Client, log *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(chiMiddleware.CleanPath)
	r.Use(RequestIDMiddleware)
	r.Use(RecoverMiddleware(log))
	r.Use(SecurityHeadersMiddleware(cfg.App.IsProd()))
	r.Use(CORSMiddleware(cfg.HTTP.AllowedOrigins))
	r.Use(AccessLogMiddleware(log))

	// Skip global 30s request timeout on SSE streaming endpoints so live chat streams stay open.
	r.Use(func(next http.Handler) http.Handler {
		timeoutMW := chiMiddleware.Timeout(30 * time.Second)(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == "/api/v1/chat/stream" || req.URL.Path == "/api/v1/admin/chat/stream" {
				next.ServeHTTP(w, req)
				return
			}
			timeoutMW.ServeHTTP(w, req)
		})
	})

	// Liveness, Readiness & Telemetry Probes
	r.Get("/healthz", h.Healthz)
	r.Get("/readyz", h.Readyz)
	r.Get("/metrics", h.Metrics)

	r.Route("/api/v1", func(v1 chi.Router) {
		// Public catalog & backend-driven CMS content
		v1.Get("/public/bootstrap", h.PublicBootstrap)
		v1.Get("/services", h.ListServices)
		v1.Get("/projects", h.ListProjects)
		v1.Get("/projects/{slug}", h.GetProjectBySlug)
		v1.Get("/team", h.ListTeam)
		v1.Get("/faqs", h.ListFAQs)

		// Public investor / founder / enterprise outreach & onboarding (rate limited)
		v1.With(RateLimitMiddleware(rdb, log, "inquiry", cfg.Rate.InquiryRPM)).
			Post("/inquiries", h.SubmitInquiry)
		v1.With(RateLimitMiddleware(rdb, log, "subscribe", cfg.Rate.InquiryRPM)).
			Post("/subscribers", h.Subscribe)
		v1.With(RateLimitMiddleware(rdb, log, "onboarding", cfg.Rate.InquiryRPM)).
			Post("/onboarding", h.SubmitOnboarding)
		v1.Get("/onboarding/invites/{token}", h.ResolveOnboardingInvite)

		// Presigned S3 upload (rate limited)
		v1.With(RateLimitMiddleware(rdb, log, "upload", cfg.Rate.InquiryRPM)).
			Post("/uploads/presign", h.PresignUpload)

		// Public Live Support Chat & Automated Concierge
		v1.Route("/chat", func(chat chi.Router) {
			chat.With(RateLimitMiddleware(rdb, log, "chat_session", cfg.Rate.InquiryRPM)).
				Post("/sessions", h.StartChatSession)
			chat.With(RateLimitMiddleware(rdb, log, "chat_msg", cfg.Rate.AuthRPM)).
				Post("/messages", h.SendChatMessage)
			chat.With(RateLimitMiddleware(rdb, log, "chat_escalate", cfg.Rate.InquiryRPM)).
				Post("/escalate", h.EscalateChat)
			chat.Get("/stream", h.StreamChatVisitor)
		})

		// Meta WhatsApp Cloud API & Payment/Monitor Webhooks
		v1.Get("/webhooks/whatsapp", h.WhatsAppWebhookVerify)
		v1.Post("/webhooks/whatsapp", h.WhatsAppWebhookReceive)
		v1.Post("/webhooks/paystack", h.PaystackWebhook)
		v1.Post("/webhooks/stripe", h.StripeWebhook)
		v1.Post("/internal/monitor/events", h.MonitorEventWebhook)

		// Tokenized Client Transparency Portal (plain-English status & value metrics)
		v1.Get("/portal/{token}/status", h.GetClientPortalStatus)
		// Signed License / Retainer Enforcement API for client websites & apps
		v1.Get("/license/status", h.GetLicenseStatus)
		// Verified Client Testimonials (submit pending / list approved)
		v1.Get("/testimonials", h.PublicListTestimonials)
		v1.With(RateLimitMiddleware(rdb, log, "testimonials", cfg.Rate.InquiryRPM)).
			Post("/testimonials", h.PublicSubmitTestimonial)

		// Authentication & Account Recovery / Bootstrap
		v1.Route("/auth", func(auth chi.Router) {
			auth.Get("/setup-status", h.SetupStatus)
			auth.With(RateLimitMiddleware(rdb, log, "auth_setup", cfg.Rate.AuthRPM)).
				Post("/setup-super-admin", h.SetupSuperAdmin)
			auth.With(RateLimitMiddleware(rdb, log, "auth", cfg.Rate.AuthRPM)).
				Post("/login", h.Login)
			auth.With(RateLimitMiddleware(rdb, log, "auth_register", cfg.Rate.AuthRPM)).
				Post("/register", h.Register)
			auth.With(RateLimitMiddleware(rdb, log, "auth_forgot", cfg.Rate.AuthRPM)).
				Post("/forgot-password", h.ForgotPassword)
			auth.With(RateLimitMiddleware(rdb, log, "auth_reset", cfg.Rate.AuthRPM)).
				Post("/reset-password", h.ResetPassword)
			auth.With(RateLimitMiddleware(rdb, log, "auth_verify_otp", cfg.Rate.AuthRPM)).
				Post("/verify-email", h.VerifyEmailOTP)
			auth.With(RateLimitMiddleware(rdb, log, "auth_resend_otp", cfg.Rate.AuthRPM)).
				Post("/resend-otp", h.ResendEmailOTP)
			auth.With(RateLimitMiddleware(rdb, log, "auth_refresh", cfg.Rate.AuthRPM)).
				Post("/refresh", h.Refresh)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, rdb, log)).
				Post("/logout", h.Logout)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, rdb, log)).
				Get("/me", h.AuthMe)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, rdb, log)).
				Get("/mfa/status", h.AuthMFAStatus)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, rdb, log)).
				Post("/mfa/enroll", h.AuthMFAEnroll)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, rdb, log)).
				Post("/mfa/confirm", h.AuthMFAConfirm)
			auth.With(AuthMiddleware(cfg.Security.JWTSecret, rdb, log)).
				Post("/mfa/disable", h.AuthMFADisable)
		})

		// Protected Super Admin / Admin / Account Manager / Support / Staff / Partner Portal
		v1.Route("/admin", func(admin chi.Router) {
			admin.Use(AuthMiddleware(cfg.Security.JWTSecret, rdb, log, domain.RoleSuperAdmin, domain.RoleAdmin, domain.RoleAccountManager, domain.RoleSupport, domain.RoleStaff, domain.RolePartner))
			admin.Get("/inquiries", h.AdminListInquiries)
			admin.Get("/inquiries/{id}", h.AdminGetInquiry)
			admin.Patch("/inquiries/{id}/status", h.AdminUpdateInquiryStatus)
			admin.Patch("/inquiries/{id}/assign", h.AdminAssignInquiry)
			admin.Get("/attachments/{id}/download", h.AdminGetAttachmentURL)
			admin.Get("/services", h.AdminListServices)
			admin.Get("/projects", h.AdminListProjects)
			admin.Get("/team", h.AdminListTeam)
			admin.Get("/faqs", h.AdminListFAQs)

			// Live Support & WhatsApp Inbox (accessible to Admin, Account Manager, Support, Staff, Partner)
			admin.Get("/chat/conversations", h.AdminListChatConversations)
			admin.Get("/chat/conversations/{id}", h.AdminGetChatConversation)
			admin.Post("/chat/conversations/{id}/reply", h.AdminReplyChat)
			admin.Patch("/chat/conversations/{id}", h.AdminUpdateChatStatus)
			admin.Get("/chat/stream", h.AdminStreamChat)

			// Account Manager + Admin + Super Admin CRM & Growth Operations
			admin.Group(func(am chi.Router) {
				am.Use(RequireRole(log, domain.RoleSuperAdmin, domain.RoleAdmin, domain.RoleAccountManager))
				am.Get("/subscribers", h.AdminListSubscribers)
				am.Post("/subscribers/bulk", h.AdminBulkImportSubscribers)
				am.Get("/onboarding", h.AdminListOnboardings)
				am.Post("/onboarding", h.AdminCreateOnboarding)
				am.Patch("/onboarding/{id}/status", h.AdminUpdateOnboardingStatus)
				am.Delete("/onboarding/{id}", h.AdminDeleteOnboarding)
				am.Get("/onboarding/invites", h.AdminListOnboardingInvites)
				am.Post("/onboarding/invites", h.AdminCreateOnboardingInvite)
				am.Get("/campaigns", h.AdminListEmailCampaigns)
				am.Post("/campaigns/send", h.AdminSendEmailCampaign)
				am.Post("/campaigns/test", h.AdminSendTestCampaignEmail)
				am.Get("/platforms", h.AdminListPlatforms)
				am.Post("/platforms", h.AdminCreatePlatform)
				am.Get("/approvals", h.AdminListApprovals)
				am.Post("/approvals", h.AdminCreateApproval)
				am.Get("/testimonials", h.AdminListTestimonials)
				am.Patch("/testimonials/{id}/status", h.AdminUpdateTestimonialStatus)
				am.Get("/plans", h.AdminListPlans)
				am.Get("/subscriptions", h.AdminListSubscriptions)
				am.Post("/subscriptions", h.AdminCreateSubscription)
				am.Get("/incidents", h.AdminListIncidents)
				am.Post("/work-logs", h.AdminCreateWorkLog)
				am.Post("/reports/generate", h.AdminGenerateReport)
				am.Get("/reports/{id}/download", h.AdminDownloadReport)
			})

			// Strict Admin + Super Admin mutations
			admin.Group(func(strict chi.Router) {
				strict.Use(RequireRole(log, domain.RoleSuperAdmin, domain.RoleAdmin))
				strict.Get("/audit-logs", h.AdminListAuditLogs)
				strict.Post("/services", h.AdminCreateService)
				strict.Post("/plans", h.AdminCreatePlan)
				strict.Patch("/subscriptions/{id}/status", h.AdminUpdateSubscriptionStatus)
				strict.With(RequireRole(log, domain.RoleSuperAdmin)).
					Patch("/approvals/{id}/review", h.AdminReviewApproval)
				strict.Patch("/services/{id}", h.AdminUpdateService)
				strict.Delete("/services/{id}", h.AdminDeleteService)
				strict.Get("/users", h.AdminListUsers)
				strict.Post("/users", h.AdminCreateUser)
				strict.Patch("/users/{id}", h.AdminUpdateUser)
				strict.Get("/staff-invites", h.AdminListStaffInvites)
				strict.Post("/staff-invites", h.AdminCreateStaffInvite)
				strict.Get("/site-settings", h.AdminGetSiteSettings)
				strict.Put("/site-settings/{key}", h.AdminUpsertSiteSetting)
				strict.Post("/projects", h.AdminCreateProject)
				strict.Patch("/projects/{id}", h.AdminUpdateProject)
				strict.Delete("/projects/{id}", h.AdminDeleteProject)
				strict.Post("/team", h.AdminCreateTeamMember)
				strict.Patch("/team/{id}", h.AdminUpdateTeamMember)
				strict.Delete("/team/{id}", h.AdminDeleteTeamMember)
				strict.Post("/faqs", h.AdminCreateFAQ)
				strict.Patch("/faqs/{id}", h.AdminUpdateFAQ)
				strict.Delete("/faqs/{id}", h.AdminDeleteFAQ)
				strict.Get("/financials", h.AdminListFinancials)
				strict.Post("/financials", h.AdminCreateFinancial)
				strict.Patch("/financials/{id}/status", h.AdminUpdateFinancialStatus)
			})
		})
	})

	return r
}
