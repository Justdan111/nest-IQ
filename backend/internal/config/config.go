// Package config reads the server's settings from the environment.
package config

import (
	"errors"
	"fmt"
	"strconv"
)

type Config struct {
	Port        int
	DatabaseURL string
	JWTSecret   string
}

// Load takes a lookup function instead of calling os.Getenv itself, so tests
// can pass in fake values.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{Port: 8080, DatabaseURL: getenv("DATABASE_URL"), JWTSecret: getenv("JWT_SECRET")}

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
	return cfg, nil
}
