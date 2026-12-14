package httptransport

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
)

// ErrorBody represents a structured API error payload.
type ErrorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

// Envelope wraps all JSON API responses in a consistent data/error structure.
type Envelope struct {
	Data  any        `json:"data,omitempty"`
	Error *ErrorBody `json:"error,omitempty"`
}

// WriteJSON writes a JSON-encoded Envelope with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{Data: data})
}

// WriteError maps domain errors to HTTP status codes with strict zero-error logging:
// 4xx client errors are logged at Info/Warn; only 5xx faults are logged at Error.
func WriteError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	reqID := observability.RequestIDFromContext(r.Context())
	l := observability.FromContext(r.Context(), log)

	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		status := statusFromSentinel(appErr.Err)
		if status >= 500 {
			l.Error("request failed", slog.Int("status", status), slog.String("error", err.Error()))
		} else {
			l.Info("client request rejected", slog.Int("status", status), slog.String("code", appErr.Code))
		}
		writeErrJSON(w, status, ErrorBody{
			Code:      appErr.Code,
			Message:   appErr.Message,
			Fields:    appErr.Fields,
			RequestID: reqID,
		})
		return
	}

	status := statusFromSentinel(err)
	if status >= 500 {
		l.Error("internal server error", slog.Int("status", status), slog.String("error", err.Error()))
		writeErrJSON(w, status, ErrorBody{
			Code:      "INTERNAL_ERROR",
			Message:   "an unexpected error occurred",
			RequestID: reqID,
		})
		return
	}

	l.Info("client request rejected", slog.Int("status", status), slog.String("error", err.Error()))
	writeErrJSON(w, status, ErrorBody{
		Code:      "BAD_REQUEST",
		Message:   err.Error(),
		RequestID: reqID,
	})
}

func writeErrJSON(w http.ResponseWriter, status int, body ErrorBody) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{Error: &body})
}

func statusFromSentinel(err error) int {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return http.StatusUnprocessableEntity
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, domain.ErrRateLimited):
		return http.StatusTooManyRequests
	case errors.Is(err, domain.ErrServiceUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
