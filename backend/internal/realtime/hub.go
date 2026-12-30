// Package realtime pushes events to connected phones.
package realtime

import (
	"context"
	"encoding/json"
	"sync"
	"uuid"

	"github.com/coder/websocket"

	"nestiq/backend/internal/auth"
)

const (
	sendBuffer = 32 // events waiting for one phone
	maxPerUser = 20 // connections for one account

	// CloseUnauthorized tells the app to refresh its session, then reconnect.
	CloseUnauthorized websocket.StatusCode = 4401
)

// Event is every message the server sends. Each type uses some of the fields.
type Event struct {
	Type      string          `json:"type"`
	DeviceID  *uuid.UUID      `json:"device_id,omitempty"`
	CommandID *uuid.UUID      `json:"command_id,omitempty"`
	State     json.RawMessage `json:"state,omitempty"`
	Online    *bool           `json:"online,omitempty"`
	Version   int64           `json:"version,omitempty"`
	Status    string          `json:"status,omitempty"`
	Error     string          `json:"error,omitempty"`
	Code      int             `json:"code,omitempty"`
}

// client is one connected phone.
type client struct {
	identity auth.Identity
	send     chan []byte

	once   sync.Once
	done   chan struct{} // closed when the server wants this phone gone
	code   websocket.StatusCode
	reason string
}

// close asks the phone's own goroutine to hang up. It never waits, and only
// the first call counts.
func (c *client) close(code websocket.StatusCode, reason string) {
	c.once.Do(func() {
		c.code, c.reason = code, reason
		close(c.done)
	})
}

// Hub knows which phones are connected.
type Hub struct {
	mu      sync.Mutex // guards the fields below
	users   map[uuid.UUID]map[*client]struct{}
	stopped bool

	connected sync.WaitGroup
}

func NewHub() *Hub { return &Hub{users: make(map[uuid.UUID]map[*client]struct{})} }

func (h *Hub) add(identity auth.Identity) (c *client, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	phones := h.users[identity.UserID]
	if h.stopped || len(phones) >= maxPerUser {
		return nil, false
	}
	if phones == nil {
		phones = make(map[*client]struct{})
		h.users[identity.UserID] = phones
	}
	c = &client{identity: identity, send: make(chan []byte, sendBuffer), done: make(chan struct{})}
	phones[c] = struct{}{}
	h.connected.Add(1)
	return c, true
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	phones := h.users[c.identity.UserID]
	delete(phones, c)
	if len(phones) == 0 {
		delete(h.users, c.identity.UserID)
	}
	h.connected.Done()
}

// Publish queues an event for every phone of these users. It never waits for
// a phone: one that has fallen too far behind is dropped, and catches up by
// reconnecting.
func (h *Hub) Publish(userIDs []uuid.UUID, event Event) {
	message, err := json.Marshal(event)
	if err != nil {
		panic(err) // Event is always valid JSON, so this is a bug
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, id := range userIDs {
		for c := range h.users[id] {
			select {
			case c.send <- message:
			default:
				c.close(websocket.StatusTryAgainLater, "too slow")
			}
		}
	}
}

// CloseSession disconnects a phone that has signed out.
func (h *Hub) CloseSession(sessionID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, phones := range h.users {
		for c := range phones {
			if c.identity.SessionID == sessionID {
				c.close(CloseUnauthorized, "signed out")
			}
		}
	}
}

// Shutdown disconnects everyone and waits until they are gone or ctx ends.
func (h *Hub) Shutdown(ctx context.Context) {
	h.mu.Lock()
	h.stopped = true
	for _, phones := range h.users {
		for c := range phones {
			c.close(websocket.StatusGoingAway, "restarting")
		}
	}
	h.mu.Unlock()

	gone := make(chan struct{})
	go func() { h.connected.Wait(); close(gone) }()
	select {
	case <-gone:
	case <-ctx.Done():
	}
}
