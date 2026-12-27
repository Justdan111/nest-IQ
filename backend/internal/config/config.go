// Package config reads the server's settings from the environment.
package config

import (
	"errors"
	"fmt"
	"strconv"

	"nestiq/backend/internal/provider"
)

type Config struct {
	Port        int
	DatabaseURL string
	JWTSecret   string
	SimMode     provider.SimMode
	// ClientIPHeader is where the hosting proxy puts the caller's address.
	ClientIPHeader string
}

// Load takes a lookup function instead of calling os.Getenv itself, so tests
// can pass in fake values.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:           8080,
		DatabaseURL:    getenv("DATABASE_URL"),
		JWTSecret:      getenv("JWT_SECRET"),
		ClientIPHeader: getenv("CLIENT_IP_HEADER"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must be at least 32 characters")
	}
	if value := getenv("PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("PORT must be a number from 1 to 65535, got %q", value)
		}
		cfg.Port = port
	}
	cfg.SimMode = provider.SimNormal
	if value := getenv("SIM_MODE"); value != "" {
		cfg.SimMode = provider.SimMode(value)
	}
	if !cfg.SimMode.Valid() {
		return Config{}, fmt.Errorf("SIM_MODE must be normal, silent or offline, got %q", cfg.SimMode)
	}
	return cfg, nil
}
