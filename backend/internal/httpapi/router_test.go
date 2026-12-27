package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"nestiq/backend/internal/auth"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// These tests never reach the account routes, so the service can be empty.
func newTestRouter(ready ReadyFunc) http.Handler {
	return NewRouter(quietLogger(), ready, auth.NewHandler(quietLogger(), &auth.Service{}))
}

func databaseUp(context.Context) error { return nil }

func TestRoutes(t *testing.T) {
	databaseDown := func(context.Context) error { return errors.New("dial 10.0.0.5: secret detail") }

	tests := []struct {
		name, method, path string
		ready              ReadyFunc
		wantStatus         int
		wantBody           string
	}{
		{"healthy", "GET", "/healthz", databaseUp, 200, `{"status":"ok"}`},
		{"healthy even when the database is down", "GET", "/healthz", databaseDown, 200, `{"status":"ok"}`},
		{"ready", "GET", "/readyz", databaseUp, 200, `{"status":"ready"}`},
		{"not ready, cause hidden", "GET", "/readyz", databaseDown, 503, `{"error":{"code":"not_ready","message":"The service is not ready."}}`},
		{"unknown path", "GET", "/nope", databaseUp, 404, `{"error":{"code":"not_found","message":"Not found."}}`},
		{"wrong method", "POST", "/healthz", databaseUp, 405, `{"error":{"code":"method_not_allowed","message":"Method not allowed."}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTestRouter(tt.ready).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q", got)
			}
		})
	}
}

// synctest runs with a fake clock, so the two-second timeout takes no real time.
func TestReadyzGivesUpOnASlowDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hangs := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		start := time.Now()
		rec := httptest.NewRecorder()
		newTestRouter(hangs).ServeHTTP(rec, httptest.NewRequest("GET", "/readyz", nil))

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want 503", rec.Code)
		}
		if waited := time.Since(start); waited != readyTimeout {
			t.Errorf("waited %s, want %s", waited, readyTimeout)
		}
	})
}

func TestPanicBecomesJSON500(t *testing.T) {
	panics := func(context.Context) error { panic("secret detail") }
	rec := httptest.NewRecorder()
	newTestRouter(panics).ServeHTTP(rec, httptest.NewRequest("GET", "/readyz", nil))

	want := `{"error":{"code":"internal","message":"Something went wrong."}}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 500 || got != want {
		t.Errorf("got %d %s", rec.Code, got)
	}
}
