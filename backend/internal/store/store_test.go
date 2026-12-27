package store_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"nestiq/backend/internal/store"
	"nestiq/backend/internal/testdb"
)

func TestCheckSchema(t *testing.T) {
	if _, err := store.New(testdb.New(t)).CheckSchema(t.Context()); err != nil {
		t.Fatalf("CheckSchema: %v", err)
	}
}

func TestEmailIsUniqueRegardlessOfCase(t *testing.T) {
	queries := store.New(testdb.New(t))
	add := func(email string) error {
		_, err := queries.CreateUser(t.Context(), store.CreateUserParams{Name: "Test", Email: email, PasswordHash: "x"})
		return err
	}
	if err := add("dan@example.com"); err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if err := add("Dan@Example.com"); !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("got %v, want a unique violation (23505)", err)
	}
}
