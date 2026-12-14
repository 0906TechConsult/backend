package httptransport

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/redis"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/google/uuid"
)

type statusRecorder struct {
	http.ResponseWriter
	status      int
	startedAt   time.Time
	wroteHeader bool
}

// WriteHeader captures the HTTP status code and attaches X-Response-Time.
func (r *statusRecorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.wroteHeader = true
		r.Header().Set("X-Response-Time", fmt.Sprintf("%dms", time.Since(r.startedAt).Milliseconds()))
	}
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Write ensures status 200 and X-Response-Time are written before the response body.
func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(b)
}

// RequestIDMiddleware ensures every request has an X-Request-ID header and context value.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if reqID == "" {
			reqID = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", reqID)
		ctx := observability.WithRequestID(r.Context(), reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// AccessLogMiddleware logs HTTP requests cleanly without emitting false-positive ERROR logs.
func AccessLogMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK, startedAt: start}
			next.ServeHTTP(rec, r)

			durationMs := time.Since(start).Milliseconds()
			observability.Metrics.RecordHTTP(rec.status, durationMs)

			attrs := []any{
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int64("duration_ms", durationMs),
				slog.String("remote_ip", clientIP(r)),
			}

			l := observability.FromContext(r.Context(), log)
			switch {
			case rec.status >= 500:
				l.Error("http_request", attrs...)
			case rec.status >= 400:
				l.Warn("http_request", attrs...)
			default:
				l.Info("http_request", attrs...)
			}
		})
	}
}

// RecoverMiddleware catches panics and returns a safe 500 response.
func RecoverMiddleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					observability.FromContext(r.Context(), log).Error("panic recovered",
						slog.Any("panic", rec),
						slog.String("stack", string(debug.Stack())),
					)
					WriteError(w, r, log, domain.ErrInternal)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeadersMiddleware attaches baseline HTTP security headers.
func SecurityHeadersMiddleware(isProd bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
			if isProd {
				w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CORSMiddleware enforces a strict origin allowlist.
func CORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && slices.Contains(allowedOrigins, origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID, Idempotency-Key")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitMiddleware enforces Redis-backed per-IP rate limits.
func RateLimitMiddleware(rdb *redis.Client, log *slog.Logger, bucket string, rpm int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb == nil || rpm <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			ip := clientIP(r)
			key := fmt.Sprintf("rl:%s:%s:%d", bucket, ip, time.Now().UTC().Unix()/60)
			allowed, remaining, err := rdb.AllowRate(r.Context(), key, rpm, time.Minute)
			if err != nil {
				// Fail open on transient Redis issues rather than dropping legitimate users.
				observability.FromContext(r.Context(), log).Warn("rate limiter degraded", slog.String("error", err.Error()))
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rpm))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
			if !allowed {
				WriteError(w, r, log, &domain.AppError{
					Err:     domain.ErrRateLimited,
					Code:    "RATE_LIMITED",
					Message: "too many requests, please retry shortly",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// AuthMiddleware validates Bearer JWTs, checks Redis JTI revocation, and attaches actor context.
func AuthMiddleware(jwtSecret string, rdb *redis.Client, log *slog.Logger, allowedRoles ...domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				WriteError(w, r, log, domain.NewUnauthorizedError("missing bearer token"))
				return
			}
			token := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := security.VerifyJWT(jwtSecret, token)
			if err != nil {
				WriteError(w, r, log, domain.NewUnauthorizedError("invalid or expired token"))
				return
			}

			if rdb != nil && claims.JTI != "" {
				if revoked, err := rdb.IsAccessTokenRevoked(r.Context(), claims.JTI); err == nil && revoked {
					WriteError(w, r, log, domain.NewUnauthorizedError("token has been revoked"))
					return
				}
			}

			if len(allowedRoles) > 0 && !slices.Contains(allowedRoles, domain.Role(claims.Role)) {
				WriteError(w, r, log, domain.NewForbiddenError("insufficient permissions"))
				return
			}

			ctx := observability.WithActorID(r.Context(), claims.Sub)
			ctx = observability.WithActorRole(ctx, claims.Role)
			ctx = observability.WithTokenJTI(ctx, claims.JTI)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole enforces RBAC against the already-verified actor role in context.
func RequireRole(log *slog.Logger, allowedRoles ...domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := domain.Role(observability.ActorRoleFromContext(r.Context()))
			if !slices.Contains(allowedRoles, role) {
				WriteError(w, r, log, domain.NewForbiddenError("insufficient permissions"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request) string {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = strings.TrimSpace(r.RemoteAddr)
	}
	remoteIP := net.ParseIP(remoteHost)

	// Only trust X-Forwarded-For when the direct peer is a private/loopback proxy.
	if remoteIP != nil && (remoteIP.IsLoopback() || remoteIP.IsPrivate()) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			for _, part := range strings.Split(xff, ",") {
				candidate := strings.TrimSpace(part)
				if parsed := net.ParseIP(candidate); parsed != nil {
					return parsed.String()
				}
			}
		}
	}

	if remoteIP != nil {
		return remoteIP.String()
	}
	return remoteHost
}
