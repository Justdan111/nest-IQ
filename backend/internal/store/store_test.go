package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Needs a real, migrated Postgres. CI always sets TEST_DATABASE_URL.
func connect(t *testing.T) *pgx.Conn {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	conn, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

func TestCheckSchema(t *testing.T) {
	if _, err := New(connect(t)).CheckSchema(t.Context()); err != nil {
		t.Fatalf("CheckSchema: %v", err)
	}
}

func TestEmailIsUniqueRegardlessOfCase(t *testing.T) {
	ctx := t.Context()
	tx, err := connect(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) // the test leaves no rows behind

	const insert = `INSERT INTO users (name, email, password_hash) VALUES ('Test', $1, 'x')`
	if _, err := tx.Exec(ctx, insert, "case-test@example.com"); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	_, err = tx.Exec(ctx, insert, "Case-Test@Example.com")

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("got %v, want a unique violation (23505)", err)
	}
}
