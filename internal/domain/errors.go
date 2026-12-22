// Package domain defines core business entities, value types, and domain errors.
package domain

import (
	"errors"
	"fmt"
)

// Sentinel errors mapped cleanly to HTTP status codes in the transport layer.
var (
	ErrNotFound           = errors.New("resource not found")
	ErrConflict           = errors.New("resource conflict")
	ErrValidation         = errors.New("validation failed")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrRateLimited        = errors.New("rate limit exceeded")
	ErrServiceUnavailable = errors.New("service unavailable")
	ErrInternal           = errors.New("internal server error")
)

// AppError wraps a sentinel error with a safe user-facing message and optional field details.
type AppError struct {
	Err     error
	Code    string
	Message string
	Fields  map[string]string
}

func (e *AppError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Err.Error(), e.Message)
	}
	return e.Err.Error()
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// NewValidationError creates a structured 422/400 validation error.
func NewValidationError(msg string, fields map[string]string) *AppError {
	return &AppError{
		Err:     ErrValidation,
		Code:    "VALIDATION_ERROR",
		Message: msg,
		Fields:  fields,
	}
}

// NewConflictError creates a 409 conflict error.
func NewConflictError(msg string) *AppError {
	return &AppError{
		Err:     ErrConflict,
		Code:    "CONFLICT",
		Message: msg,
	}
}

// NewNotFoundError creates a 404 not-found error.
func NewNotFoundError(msg string) *AppError {
	return &AppError{
		Err:     ErrNotFound,
		Code:    "NOT_FOUND",
		Message: msg,
	}
}

// NewUnauthorizedError creates a 401 unauthorized error.
func NewUnauthorizedError(msg string) *AppError {
	return &AppError{
		Err:     ErrUnauthorized,
		Code:    "UNAUTHORIZED",
		Message: msg,
	}
}

// NewForbiddenError creates a 403 forbidden error.
func NewForbiddenError(msg string) *AppError {
	return &AppError{
		Err:     ErrForbidden,
		Code:    "FORBIDDEN",
		Message: msg,
	}
}

// NewServiceUnavailableError creates a 503 service-unavailable error.
func NewServiceUnavailableError(code, msg string) *AppError {
	return &AppError{
		Err:     ErrServiceUnavailable,
		Code:    code,
		Message: msg,
	}
}
