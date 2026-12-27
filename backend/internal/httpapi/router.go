// Package httpapi turns HTTP requests into calls to the rest of the service.
package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"nestiq/backend/internal/web"
)

// NewRouter receives everything the handlers need as arguments. There are no
// global variables, so a test can build a router with fakes. Each feature adds
// its own routes under /v1.
func NewRouter(logger *slog.Logger, ready ReadyFunc, features ...func(chi.Router)) chi.Router {
	r := chi.NewRouter()

	// Middleware wraps every request, in this order. Logging is outside
	// recovery so that a panic is still logged as a 500.
	r.Use(middleware.RequestID)
	r.Use(logRequests(logger))
	r.Use(recoverPanics(logger))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		web.NotFound(w)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		web.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})

	r.Get("/healthz", handleHealthz)
	r.Get("/readyz", handleReadyz(logger, ready))

	r.Route("/v1", func(v1 chi.Router) {
		for _, routes := range features {
			routes(v1)
		}
	})

	return r
}
