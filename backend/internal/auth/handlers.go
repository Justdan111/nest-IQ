package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"nestiq/backend/internal/web"
)

const (
	attemptsPerIP = 30 // sign-ins and sign-ups together
	ipWindow      = 5 * time.Minute

	// The strict limit counts one sender's attempts on one account, so a
	// stranger's wrong passwords do not lock out the owner. The limit per
	// account is a ceiling on guessing from many addresses, set higher than one
	// address can reach.
	loginsPerEmailAndIP = 10
	loginsPerEmail      = 100
	loginWindow         = 15 * time.Minute
)

type Handler struct {
	logger       *slog.Logger
	service      *Service
	byIP         *web.Limiter
	byEmailAndIP *web.Limiter
	byEmail      *web.Limiter
}

func NewHandler(logger *slog.Logger, service *Service) *Handler {
	return &Handler{
		logger:       logger,
		service:      service,
		byIP:         web.NewLimiter(attemptsPerIP, ipWindow),
		byEmailAndIP: web.NewLimiter(loginsPerEmailAndIP, loginWindow),
		byEmail:      web.NewLimiter(loginsPerEmail, loginWindow),
	}
}

func (h *Handler) Routes(r chi.Router) {
	r.With(h.limitByIP).Post("/auth/register", h.register)
	r.With(h.limitByIP).Post("/auth/login", h.login)
	r.Post("/auth/refresh", h.refresh)
	r.Post("/auth/logout", h.logout)
	r.With(RequireUser(h.service.tokens)).Get("/me", h.me)
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !web.Decode(w, r, &body) {
		return
	}
	name, email := strings.TrimSpace(body.Name), normalizeEmail(body.Email)
	switch {
	case name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsFunc(name, unicode.IsControl):
		web.InvalidField(w, "name", "Enter your name, up to 100 characters.")
		return
	case !validEmail(email):
		web.InvalidField(w, "email", "Enter a valid email address.")
		return
	case utf8.RuneCountInString(body.Password) < 8 || utf8.RuneCountInString(body.Password) > 128:
		web.InvalidField(w, "password", "Use a password of 8 to 128 characters.")
		return
	}

	session, err := h.service.Register(r.Context(), name, email, body.Password)
	if errors.Is(err, ErrEmailTaken) {
		web.Error(w, http.StatusConflict, "email_taken", "An account already uses this email.")
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, session)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !web.Decode(w, r, &body) {
		return
	}
	email := normalizeEmail(body.Email)
	if !validEmail(email) || utf8.RuneCountInString(body.Password) > 128 {
		invalidCredentials(w) // no account can have these
		return
	}
	sender := email + " " + web.ClientIP(r)
	if ok, wait := h.byEmailAndIP.Allow(sender); !ok {
		web.TooManyRequests(w, wait)
		return
	}
	if ok, wait := h.byEmail.Allow(email); !ok {
		web.TooManyRequests(w, wait)
		return
	}

	session, err := h.service.Login(r.Context(), email, body.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		invalidCredentials(w)
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	h.byEmailAndIP.Reset(sender)
	web.JSON(w, http.StatusOK, session)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	token, ok := decodeRefreshToken(w, r)
	if !ok {
		return
	}
	session, err := h.service.Refresh(r.Context(), token)
	if errors.Is(err, ErrInvalidSession) {
		unauthorized(w)
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, session)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token, ok := decodeRefreshToken(w, r)
	if !ok {
		return
	}
	if err := h.service.Logout(r.Context(), token); err != nil {
		h.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	user, err := h.service.User(r.Context(), CurrentUser(r.Context()).UserID)
	if errors.Is(err, ErrInvalidSession) {
		unauthorized(w)
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, user)
}

func (h *Handler) limitByIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := h.byIP.Allow(web.ClientIP(r)); !ok {
			web.TooManyRequests(w, wait)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) internal(w http.ResponseWriter, r *http.Request, err error) {
	h.logger.ErrorContext(r.Context(), "auth request failed", "path", r.URL.Path, "error", err)
	web.Error(w, http.StatusInternalServerError, "internal", "Something went wrong.")
}

func decodeRefreshToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	ok := web.Decode(w, r, &body)
	return body.RefreshToken, ok
}

func invalidCredentials(w http.ResponseWriter) {
	web.Error(w, http.StatusUnauthorized, "invalid_credentials", "Wrong email or password.")
}

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	// The comparison refuses forms like "Dan <dan@example.com>".
	return err == nil && address.Address == email && len(email) <= 254 && !strings.ContainsFunc(email, unicode.IsControl)
}
