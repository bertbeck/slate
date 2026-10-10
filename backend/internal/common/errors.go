package common

import (
	"errors"
	"fmt"
	"net/http"
)

// Error codes used across the API (see docs/API.md "Conventions").
const (
	CodeBadRequest   = "bad_request"
	CodeUnauthorized = "unauthorized"
	CodeForbidden    = "forbidden"
	CodeNotFound     = "not_found"
	CodeConflict     = "conflict"
	CodeRateLimited  = "rate_limited"
	CodeInternal     = "internal"
	// CodeInvitationExpired is returned when an invitation token is no longer usable.
	CodeInvitationExpired = "invitation_expired"
	// CodeSprintActive is returned when a second sprint would become active.
	CodeSprintActive = "sprint_active"
)

// APIError is the canonical error type returned by services and handlers.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

func newErr(status int, code, format string, args ...any) *APIError {
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	return &APIError{Status: status, Code: code, Message: msg}
}

func ErrBadRequest(format string, args ...any) *APIError {
	return newErr(http.StatusBadRequest, CodeBadRequest, format, args...)
}
func ErrUnauthorized(format string, args ...any) *APIError {
	return newErr(http.StatusUnauthorized, CodeUnauthorized, format, args...)
}
func ErrForbidden(format string, args ...any) *APIError {
	return newErr(http.StatusForbidden, CodeForbidden, format, args...)
}
func ErrNotFound(format string, args ...any) *APIError {
	return newErr(http.StatusNotFound, CodeNotFound, format, args...)
}
func ErrConflict(format string, args ...any) *APIError {
	return newErr(http.StatusConflict, CodeConflict, format, args...)
}
func ErrRateLimited(format string, args ...any) *APIError {
	return newErr(http.StatusTooManyRequests, CodeRateLimited, format, args...)
}
func ErrInternal(format string, args ...any) *APIError {
	return newErr(http.StatusInternalServerError, CodeInternal, format, args...)
}
func ErrInvitationExpired(format string, args ...any) *APIError {
	return newErr(http.StatusGone, CodeInvitationExpired, format, args...)
}
func ErrSprintActive(format string, args ...any) *APIError {
	return newErr(http.StatusConflict, CodeSprintActive, format, args...)
}

// IsNotFound reports whether err is a not_found APIError.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == CodeNotFound
}

// AsAPIError normalises any error into an *APIError.
func AsAPIError(err error) *APIError {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return ErrInternal("something went wrong on our side")
}
