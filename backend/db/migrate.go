// Package db holds the migrations and applies them.
package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// The SQL files are copied into the program when it is built, so the deployed
// image needs nothing but the binary.
//
//go:embed migrations/*.sql
var files embed.FS

// Migrate applies every migration the database does not have yet and returns
// how many that was.
func Migrate(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	migrations, err := fs.Sub(files, "migrations")
	if err != nil {
		return 0, err
	}
	conn := stdlib.OpenDBFromPool(pool) // goose speaks database/sql, not pgx
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations)
	if err != nil {
		return 0, fmt.Errorf("read migrations: %w", err)
	}
	applied, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("apply migrations: %w", err)
	}
	return len(applied), nil
}
