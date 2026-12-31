package device

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/web"
)

const commandsPerMinute = 120 // for one user

type Handler struct {
	logger      *slog.Logger
	service     *Service
	requireUser func(http.Handler) http.Handler
	byUser      *web.Limiter
}

func NewHandler(logger *slog.Logger, service *Service, requireUser func(http.Handler) http.Handler) *Handler {
	return &Handler{logger: logger, service: service, requireUser: requireUser, byUser: web.NewLimiter(commandsPerMinute, time.Minute)}
}

func (h *Handler) Routes(r chi.Router) {
	signedIn := r.With(h.requireUser)
	signedIn.Get("/homes/{homeID}/devices", h.list)
	signedIn.Post("/devices/{deviceID}/commands", h.send)
}

type deviceResponse struct {
	ID           uuid.UUID       `json:"id"`
	HomeID       uuid.UUID       `json:"home_id"`
	Type         string          `json:"type"`
	Name         string          `json:"name"`
	Capabilities json.RawMessage `json:"capabilities"`
	Options      json.RawMessage `json:"options"`
	State        json.RawMessage `json:"state"`
	Online       bool            `json:"online"`
	Version      int64           `json:"version"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	homeID, err := uuid.Parse(chi.URLParam(r, "homeID"))
	if err != nil {
		web.NotFound(w)
		return
	}
	rows, err := h.service.List(r.Context(), auth.CurrentUser(r.Context()).UserID, homeID)
	if errors.Is(err, ErrNotFound) {
		web.NotFound(w)
		return
	}
	if err != nil {
		web.Internal(w, r, h.logger, err)
		return
	}
	devices := make([]deviceResponse, len(rows)) // never nil, so JSON has [] and not null
	for i, row := range rows {
		devices[i] = deviceResponse(row)
	}
	web.JSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (h *Handler) send(w http.ResponseWriter, r *http.Request) {
	deviceID, err := uuid.Parse(chi.URLParam(r, "deviceID"))
	if err != nil {
		web.NotFound(w)
		return
	}
	userID := auth.CurrentUser(r.Context()).UserID
	if ok, wait := h.byUser.Allow(userID.String()); !ok {
		web.TooManyRequests(w, wait)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 100 || strings.ContainsFunc(key, func(c rune) bool { return c <= ' ' || c > '~' }) {
		web.InvalidField(w, "Idempotency-Key", "Send an Idempotency-Key header of 1 to 100 characters.")
		return
	}
	var body struct {
		Capability string          `json:"capability"`
		Value      json.RawMessage `json:"value"`
	}
	if !web.Decode(w, r, &body) {
		return
	}

	command, err := h.service.Send(r.Context(), userID, deviceID, key, body.Capability, body.Value)
	switch {
	case errors.Is(err, ErrNotFound):
		web.NotFound(w)
	case errors.Is(err, ErrUnsupported):
		web.InvalidField(w, "capability", "This device cannot do that.")
	case errors.Is(err, ErrKeyReused):
		web.Error(w, http.StatusConflict, "idempotency_key_reused", "This key was used for a different command.")
	case err != nil:
		web.Internal(w, r, h.logger, err)
	default:
		web.JSON(w, http.StatusAccepted, command)
	}
}
