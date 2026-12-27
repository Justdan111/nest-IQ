package auth

import (
	"context"
	"net/http"
	"strings"

	"nestiq/backend/internal/web"
)

type identityKey struct{} // a private type, so no other package can clash

// RequireUser lets a request through only with a valid access token from a
// sign-in that is still active, and records who sent it.
func (h *Handler) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			unauthorized(w)
			return
		}
		identity, err := h.service.tokens.Verify(token)
		if err != nil {
			unauthorized(w)
			return
		}
		// The token alone would keep working for up to 15 minutes after a
		// sign-out, which is too long for something that controls a home.
		active, err := h.service.SessionActive(r.Context(), identity.SessionID)
		if err != nil {
			web.Internal(w, r, h.logger, err)
			return
		}
		if !active {
			unauthorized(w)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, identity)))
	})
}

// CurrentUser returns who sent the request. It panics outside RequireUser,
// because that is a mistake in the routes and must not pass as "nobody".
func CurrentUser(ctx context.Context) Identity {
	return ctx.Value(identityKey{}).(Identity)
}

func unauthorized(w http.ResponseWriter) {
	web.Error(w, http.StatusUnauthorized, "unauthorized", "Please sign in again.")
}
