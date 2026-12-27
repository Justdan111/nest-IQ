// Package home handles homes and who belongs to them.
package home

import (
	"log/slog"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/store"
	"nestiq/backend/internal/web"
)

type Handler struct {
	logger      *slog.Logger
	queries     *store.Queries
	requireUser func(http.Handler) http.Handler
}

func NewHandler(logger *slog.Logger, pool *pgxpool.Pool, requireUser func(http.Handler) http.Handler) *Handler {
	return &Handler{logger: logger, queries: store.New(pool), requireUser: requireUser}
}

func (h *Handler) Routes(r chi.Router) {
	r.With(h.requireUser).Get("/homes", h.list)
}

type homeResponse struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
	Role     string    `json:"role"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	rows, err := h.queries.ListHomes(r.Context(), auth.CurrentUser(r.Context()).UserID)
	if err != nil {
		web.Internal(w, r, h.logger, err)
		return
	}
	homes := make([]homeResponse, len(rows))
	for i, row := range rows {
		homes[i] = homeResponse(row)
	}
	web.JSON(w, http.StatusOK, map[string]any{"homes": homes})
}
