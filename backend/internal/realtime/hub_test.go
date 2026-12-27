package realtime

import (
	"testing"
	"uuid"

	"nestiq/backend/internal/auth"
)

func identity(user uuid.UUID) auth.Identity {
	return auth.Identity{UserID: user, SessionID: uuid.New()}
}

func closed(c *client) bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

func TestPublishReachesOnlyTheGivenUsers(t *testing.T) {
	hub, a, b := NewHub(), uuid.New(), uuid.New()
	a1, _ := hub.add(identity(a))
	a2, _ := hub.add(identity(a))
	b1, _ := hub.add(identity(b))
	hub.Publish([]uuid.UUID{a}, Event{Type: "ready"})
	if len(a1.send) != 1 || len(a2.send) != 1 || len(b1.send) != 0 {
		t.Errorf("queued %d %d %d", len(a1.send), len(a2.send), len(b1.send))
	}
}

// A phone that stops reading must not hold up the others.
func TestSlowPhoneIsDropped(t *testing.T) {
	hub, user := NewHub(), uuid.New()
	slow, _ := hub.add(identity(user))
	for range sendBuffer + 1 {
		hub.Publish([]uuid.UUID{user}, Event{Type: "ready"})
	}
	if !closed(slow) {
		t.Error("slow phone is still connected")
	}
}

func TestCloseSessionLeavesOtherPhones(t *testing.T) {
	hub, user := NewHub(), uuid.New()
	a, _ := hub.add(identity(user))
	b, _ := hub.add(identity(user))
	hub.CloseSession(a.identity.SessionID)
	if !closed(a) || closed(b) {
		t.Errorf("a closed %v, b closed %v", closed(a), closed(b))
	}
}

func TestConnectionsPerUserAreLimited(t *testing.T) {
	hub, user := NewHub(), uuid.New()
	var last *client
	for range maxPerUser {
		c, ok := hub.add(identity(user))
		if !ok {
			t.Fatal("refused too early")
		}
		last = c
	}
	if _, ok := hub.add(identity(user)); ok {
		t.Error("one too many was accepted")
	}
	hub.remove(last)
	if _, ok := hub.add(identity(user)); !ok {
		t.Error("the freed place was not reused")
	}
}

func TestShutdownRefusesNewPhones(t *testing.T) {
	hub := NewHub()
	c, _ := hub.add(identity(uuid.New()))
	go func() { <-c.done; hub.remove(c) }()
	hub.Shutdown(t.Context())
	if _, ok := hub.add(identity(uuid.New())); ok {
		t.Error("accepted after shutdown")
	}
}
