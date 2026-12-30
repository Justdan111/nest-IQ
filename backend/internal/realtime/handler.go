package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"nestiq/backend/internal/auth"
)

const (
	authTimeout  = 5 * time.Second
	writeTimeout = 10 * time.Second
	pingInterval = 30 * time.Second
	maxMessage   = 4096 // the only message we read is a token
)

type Handler struct {
	logger        *slog.Logger
	hub           *Hub
	tokens        *auth.Tokens
	sessionActive func(context.Context, uuid.UUID) (bool, error)
}

func NewHandler(logger *slog.Logger, hub *Hub, tokens *auth.Tokens, sessionActive func(context.Context, uuid.UUID) (bool, error)) *Handler {
	return &Handler{logger: logger, hub: hub, tokens: tokens, sessionActive: sessionActive}
}

func (h *Handler) Routes(r chi.Router) { r.Get("/ws", h.serve) }

// serve runs for as long as one phone stays connected.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept has already replied
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessage)

	identity, err := h.authenticate(conn)
	if err != nil {
		hangUp(conn, CloseUnauthorized, "unauthorized")
		return
	}
	c, ok := h.hub.add(identity)
	if !ok {
		hangUp(conn, websocket.StatusTryAgainLater, "try again later")
		return
	}
	defer h.hub.remove(c)

	// Check for a sign-out only after joining the hub. The other way round, a
	// sign-out between the two steps would be missed.
	ctx, cancel := context.WithTimeout(context.Background(), authTimeout)
	active, err := h.sessionActive(ctx, identity.SessionID)
	cancel()
	if err != nil {
		h.logger.Error("check session for socket", "error", err)
		hangUp(conn, websocket.StatusInternalError, "try again later")
		return
	}
	if !active {
		hangUp(conn, CloseUnauthorized, "signed out")
		return
	}

	h.pump(conn, c)
}

func (h *Handler) authenticate(conn *websocket.Conn) (auth.Identity, error) {
	ctx, cancel := context.WithTimeout(context.Background(), authTimeout)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		return auth.Identity{}, err
	}
	var message struct {
		Type  string `json:"type"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return auth.Identity{}, err
	}
	if message.Type != "auth" {
		return auth.Identity{}, errors.New("the first message must be auth")
	}
	return h.tokens.Verify(message.Token)
}

// pump sends events until the phone leaves, falls silent or loses its right
// to be here.
func (h *Handler) pump(conn *websocket.Conn, c *client) {
	// The phone has nothing more to say. CloseRead still answers pings and
	// notices when it hangs up.
	left := conn.CloseRead(context.Background())

	expired := time.NewTimer(time.Until(c.identity.ExpiresAt))
	defer expired.Stop()
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()

	if write(conn, []byte(`{"type":"ready"}`)) != nil {
		return
	}
	for {
		select {
		case message := <-c.send:
			if write(conn, message) != nil {
				return
			}
		case <-ping.C:
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := conn.Ping(ctx)
			cancel()
			if err != nil {
				return
			}
		case <-c.done:
			hangUp(conn, c.code, c.reason)
			return
		case <-expired.C:
			hangUp(conn, CloseUnauthorized, "token expired")
			return
		case <-left.Done():
			return
		}
	}
}

// hangUp says goodbye in an ordinary message before the real close. Some
// hosting proxies drop the close code, and the phone would only notice about
// 20 seconds later that the connection had ended.
func hangUp(conn *websocket.Conn, code websocket.StatusCode, reason string) {
	message, err := json.Marshal(Event{Type: "closing", Code: int(code)})
	if err != nil {
		panic(err) // Event is always valid JSON, so this is a bug
	}
	_ = write(conn, message) // if this fails, the phone has already gone
	conn.Close(code, reason)
}

func write(conn *websocket.Conn, message []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, message)
}
