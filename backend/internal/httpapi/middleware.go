package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"nestiq/backend/internal/web"
)

// logRequests writes one line per request. It logs the path but not the query
// string, headers or body, because those can hold private data.
func logRequests(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			// The wrapper remembers the status code, which a plain
			// ResponseWriter does not let us read back.
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			logger.InfoContext(r.Context(), "request",
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"duration_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}

// recoverPanics turns a crash in one handler into a 500 for that request.
func recoverPanics(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				cause := recover()
				if cause == nil {
					return
				}
				if cause == http.ErrAbortHandler {
					panic(cause) // net/http uses this one on purpose
				}
				logger.ErrorContext(r.Context(), "panic",
					"request_id", middleware.GetReqID(r.Context()),
					"cause", cause,
					"stack", string(debug.Stack()),
				)
				web.Error(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			}()
			next.ServeHTTP(w, r)
		})
	}
}
