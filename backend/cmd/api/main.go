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

	"nestiq/backend/db"
	"nestiq/backend/internal/auth"
	"nestiq/backend/internal/config"
	"nestiq/backend/internal/connection"
	"nestiq/backend/internal/device"
	"nestiq/backend/internal/home"
	"nestiq/backend/internal/httpapi"
	"nestiq/backend/internal/provider"
	"nestiq/backend/internal/realtime"
	"nestiq/backend/internal/store"
	"nestiq/backend/internal/web"
)

const shutdownTimeout = 10 * time.Second

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	command := run
	switch args := os.Args[1:]; {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "migrate":
		command = migrate
	case len(args) == 2 && args[0] == "add-light":
		command = func(logger *slog.Logger) error { return addLight(logger, args[1]) }
	default:
		logger.Error("usage: api [migrate | add-light <account email>]")
		os.Exit(2)
	}
	if err := command(logger); err != nil {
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

	tokens, hub := auth.NewTokens(cfg.JWTSecret), realtime.NewHub()
	accounts, err := auth.NewService(pool, tokens, hub.CloseSession)
	if err != nil {
		return err
	}
	devices := device.NewService(logger, pool, hub, func(name string) (provider.Provider, error) {
		if name == "sim" {
			return provider.NewSim(cfg.SimMode), nil
		}
		if name == "cozylife" && cfg.CozyLifeIP != "" {
			return provider.NewCozyLife(cfg.CozyLifeIP), nil
		}
		return nil, fmt.Errorf("unknown provider %q", name)
	})
	accountRoutes := auth.NewHandler(logger, accounts, web.ClientIP(cfg.ClientIPHeader))
	go startDevices(ctx, logger, devices, time.Now())

	server := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.Port),
		Handler: httpapi.NewRouter(logger, ready,
			accountRoutes.Routes,
			home.NewHandler(logger, pool, accountRoutes.RequireUser).Routes,
			device.NewHandler(logger, devices, accountRoutes.RequireUser).Routes,
			realtime.NewHandler(logger, hub, tokens, accounts.SessionActive).Routes,
		),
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
	// First stop taking requests, then let commands finish, and only then
	// disconnect the phones, so they still hear the results.
	err = server.Shutdown(shutdownCtx)
	devices.Shutdown(shutdownCtx)
	hub.Shutdown(shutdownCtx)
	if err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.Info("stopped")
	return nil
}

// migrate updates the database and exits. It runs before each deploy, so a
// failed migration stops the deploy and the old version keeps running.
func migrate(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()
	applied, err := db.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	logger.Info("database is up to date", "applied", applied)
	return nil
}

// addLight links the CozyLife light at COZYLIFE_IP to an account's home. It is
// a command rather than an API route, so nobody on the internet can make the
// server connect to an address they choose.
func addLight(logger *slog.Logger, email string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if cfg.CozyLifeIP == "" {
		return errors.New("COZYLIFE_IP is required")
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()
	devices, err := connection.AddToAccount(ctx, pool, email, "cozylife", provider.NewCozyLife(cfg.CozyLifeIP))
	if err != nil {
		return err
	}
	for _, d := range devices {
		logger.Info("added", "name", d.Name, "capabilities", d.Capabilities)
	}
	return nil
}

// startDevices keeps trying, because the database may start later than the API.
func startDevices(ctx context.Context, logger *slog.Logger, devices *device.Service, startedAt time.Time) {
	for {
		err := devices.FailInterrupted(ctx, startedAt)
		if err == nil {
			err = devices.Listen(ctx)
		}
		if err == nil || ctx.Err() != nil {
			return
		}
		logger.Warn("could not start devices, will retry", "error", err)
		select {
		case <-time.After(5 * time.Second):
		case <-ctx.Done():
			return
		}
	}
}
