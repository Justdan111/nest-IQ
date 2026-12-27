// Package web holds the HTTP helpers that every feature shares.
package web

import (
	"encoding/json"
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
