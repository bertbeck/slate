package slatesdk

import (
	"encoding/json"
	"errors"
	"net/http"
)

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes Slate's standard error shape:
// {"error":{"code":"...","message":"..."}}.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// WriteHostError maps a Host error to the matching HTTP response.
func WriteHostError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrNotDeclared):
		WriteError(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrTooLarge):
		WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		WriteError(w, http.StatusInternalServerError, "internal", "plugin error")
	}
}
