// Package observability provides structured JSON logging, context correlation, and Prometheus metrics.
package observability

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
)

type ctxKey string

const (
	requestIDKey ctxKey = "request_id"
	actorIDKey   ctxKey = "actor_id"
	actorRoleKey ctxKey = "actor_role"
	tokenJTIKey  ctxKey = "token_jti"
)

var sensitiveKeys = map[string]struct{}{
	"password":      {},
	"password_hash": {},
	"token":         {},
	"access_token":  {},
	"refresh_token": {},
	"authorization": {},
	"cookie":        {},
	"secret":        {},
	"jwt_secret":    {},
	"api_key":       {},
	"secret_key":    {},
}

// NewLogger constructs a structured slog.Logger with automatic secret/PII redaction.
func NewLogger(levelStr, format, serviceName, version, env string) *slog.Logger {
	return NewLoggerWithWriter(os.Stdout, levelStr, format, serviceName, version, env)
}

// NewLoggerWithWriter constructs a logger writing to w (useful for tests).
func NewLoggerWithWriter(w io.Writer, levelStr, format, serviceName, version, env string) *slog.Logger {
	level := parseLevel(levelStr)
	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if _, ok := sensitiveKeys[strings.ToLower(a.Key)]; ok {
				return slog.String(a.Key, "[REDACTED]")
			}
			return a
		},
	}

	var handler slog.Handler
	if strings.EqualFold(format, "text") {
		handler = slog.NewTextHandler(w, opts)
	} else {
		handler = slog.NewJSONHandler(w, opts)
	}

	return slog.New(handler).With(
		slog.String("service", serviceName),
		slog.String("version", version),
		slog.String("env", env),
	)
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// WithRequestID attaches a request ID to ctx.
func WithRequestID(ctx context.Context, reqID string) context.Context {
	return context.WithValue(ctx, requestIDKey, reqID)
}

// RequestIDFromContext extracts the request ID from ctx.
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// WithActorID attaches an authenticated actor ID to ctx.
func WithActorID(ctx context.Context, actorID string) context.Context {
	return context.WithValue(ctx, actorIDKey, actorID)
}

// ActorIDFromContext extracts the authenticated actor ID from ctx.
func ActorIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(actorIDKey).(string); ok {
		return v
	}
	return ""
}

// WithActorRole attaches an authenticated actor role to ctx.
func WithActorRole(ctx context.Context, role string) context.Context {
	return context.WithValue(ctx, actorRoleKey, role)
}

// ActorRoleFromContext extracts the authenticated actor role from ctx.
func ActorRoleFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(actorRoleKey).(string); ok {
		return v
	}
	return ""
}

// WithTokenJTI attaches the verified JWT JTI to ctx.
func WithTokenJTI(ctx context.Context, jti string) context.Context {
	return context.WithValue(ctx, tokenJTIKey, jti)
}

// TokenJTIFromContext extracts the JWT JTI from ctx.
func TokenJTIFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(tokenJTIKey).(string); ok {
		return v
	}
	return ""
}

// FromContext enriches base with request_id and actor_id if present on ctx.
func FromContext(ctx context.Context, base *slog.Logger) *slog.Logger {
	l := base
	if reqID := RequestIDFromContext(ctx); reqID != "" {
		l = l.With(slog.String("request_id", reqID))
	}
	if actorID, ok := ctx.Value(actorIDKey).(string); ok && actorID != "" {
		l = l.With(slog.String("actor_id", actorID))
	}
	return l
}
