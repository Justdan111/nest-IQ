package connection_test

import (
	"errors"
	"testing"
	"uuid"

	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/connection"
	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/testdb"
)

func TestAddToAccount(t *testing.T) {
	pool := testdb.New(t)
	accounts, err := auth.NewService(pool, auth.NewTokens("0123456789abcdef0123456789abcdef"), func(uuid.UUID) {})
	if err != nil {
		t.Fatal(err)
	}
	alice, err := accounts.Register(t.Context(), "Alice", "alice@example.com", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.Register(t.Context(), "Bob", "bob@example.com", "correct horse"); err != nil {
		t.Fatal(err)
	}

	real := provider.NewSim(provider.SimNormal) // stands in for a real brand
	if _, err := connection.AddToAccount(t.Context(), pool, "alice@example.com", "cozylife", real); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM devices d JOIN connections c ON c.id = d.connection_id
		JOIN home_members m ON m.home_id = d.home_id WHERE c.provider = 'cozylife' AND m.user_id = $1`, alice.User.ID).Scan(&count); err != nil || count != 2 {
		t.Errorf("alice has %d, %v", count, err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM connections WHERE provider = 'cozylife'`).Scan(&count); err != nil || count != 1 {
		t.Errorf("%d connections in all, %v", count, err)
	}
	if _, err := connection.AddToAccount(t.Context(), pool, "alice@example.com", "cozylife", real); !errors.Is(err, connection.ErrAlreadyAdded) {
		t.Errorf("twice: got %v", err)
	}
	if _, err := connection.AddToAccount(t.Context(), pool, "nobody@example.com", "cozylife", real); err == nil {
		t.Error("an unknown account was accepted")
	}
}
