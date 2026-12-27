package config

import (
	"strings"
	"testing"
)

const testURL = "postgres://nestiq:hunter2@localhost:5432/nestiq"

// env builds a fake environment, so tests never touch the real one.
func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": testURL}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 8080 || cfg.DatabaseURL != testURL {
		t.Fatalf("got port %d and url %q", cfg.Port, cfg.DatabaseURL)
	}
}

func TestLoadRejectsBadSettings(t *testing.T) {
	tests := []struct {
		name, port, url, wantInError string
	}{
		{"missing database url", "", "", "DATABASE_URL"},
		{"port is not a number", "abc", testURL, "PORT"},
		{"port is zero", "0", testURL, "PORT"},
		{"port is too large", "70000", testURL, "PORT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(map[string]string{"PORT": tt.port, "DATABASE_URL": tt.url}))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantInError) {
				t.Errorf("error %q does not mention %s", err, tt.wantInError)
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Error("error leaks the database password")
			}
		})
	}
}
