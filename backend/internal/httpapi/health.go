package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// ReadyFunc returns nil when the service can do useful work.
type ReadyFunc func(context.Context) error

const readyTimeout = 2 * time.Second

type statusResponse struct {
	Status string `json:"status"`
}

// handleHealthz answers "is the process alive?". It does not touch the
// database: restarting the API would not fix a database that is down.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

// handleReadyz answers "can it serve requests now?".
func handleReadyz(logger *slog.Logger, ready ReadyFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := ready(ctx); err != nil {
			// The cause goes to our log, never to the caller.
			logger.WarnContext(ctx, "not ready", "error", err)
			writeError(w, http.StatusServiceUnavailable, "not_ready", "The service is not ready.")
			return
		}
		writeJSON(w, http.StatusOK, statusResponse{Status: "ready"})
	}
}
