// Package web holds the HTTP helpers that every feature shares.
package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type errorResponse struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`            // stable, for the app to check
	Message string `json:"message"`         // safe to show to a person
	Field   string `json:"field,omitempty"` // the input to correct, if there is one
}

func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so a failed write (usually a phone that lost
	// its connection) cannot be reported to the caller.
	_ = json.NewEncoder(w).Encode(body)
}

func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, errorResponse{errorDetail{Code: code, Message: message}})
}

// InvalidField tells the app which input to highlight.
func InvalidField(w http.ResponseWriter, field, message string) {
	JSON(w, http.StatusBadRequest, errorResponse{errorDetail{Code: "invalid_input", Message: message, Field: field}})
}

// NotFound is also the reply for things that belong to someone else, so ids
// cannot be tested to see which exist.
func NotFound(w http.ResponseWriter) {
	Error(w, http.StatusNotFound, "not_found", "Not found.")
}

// Internal logs the cause and tells the caller nothing about it.
func Internal(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	Error(w, http.StatusInternalServerError, "internal", "Something went wrong.")
}
