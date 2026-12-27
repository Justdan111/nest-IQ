// Command api runs the NestIQ HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/config"
	"nestiq/backend/internal/httpapi"
	"nestiq/backend/internal/store"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

// run holds the real work because os.Exit skips deferred calls. Returning an
// error to main lets every defer here run first.
func run(logger *slog.Logger) error {
	// ctx is cancelled on Ctrl+C (SIGINT) or a stop from Docker (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// The pool connects when first used, so the API can start before the
	// database and /readyz reports the difference.
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	queries := store.New(pool)
	ready := func(ctx context.Context) error {
		_, err := queries.CheckSchema(ctx)
		return err
	}

	accounts, err := auth.NewService(pool, auth.NewTokens(cfg.JWTSecret))
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           httpapi.NewRouter(logger, ready, auth.NewHandler(logger, accounts)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// ListenAndServe blocks, so it runs in its own goroutine and reports back
	// through a channel.
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("api listening", "port", cfg.Port)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("serve: %w", err) // for example, the port is taken
	case <-ctx.Done():
	}
	stop() // a second Ctrl+C now kills the process at once

	logger.Info("shutting down")
	// ctx is already cancelled, so shutdown needs a fresh one.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.Info("stopped")
	return nil
}
