package config

import (
	"strings"
	"testing"
)

const (
	testURL    = "postgres://nestiq:hunter2@localhost:5432/nestiq"
	testSecret = "0123456789abcdef0123456789abcdef"
)

// env builds a fake environment, so tests never touch the real one.
func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": testURL, "JWT_SECRET": testSecret}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 8080 || cfg.DatabaseURL != testURL || cfg.JWTSecret != testSecret {
		t.Fatalf("got port %d and url %q", cfg.Port, cfg.DatabaseURL)
	}
}

func TestLoadRejectsBadSettings(t *testing.T) {
	tests := []struct {
		name, port, url, secret, wantInError string
	}{
		{"missing database url", "", "", testSecret, "DATABASE_URL"},
		{"port is not a number", "abc", testURL, testSecret, "PORT"},
		{"port is zero", "0", testURL, testSecret, "PORT"},
		{"port is too large", "70000", testURL, testSecret, "PORT"},
		{"missing secret", "", testURL, "", "JWT_SECRET"},
		{"short secret", "", testURL, "hunter2", "JWT_SECRET"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(map[string]string{"PORT": tt.port, "DATABASE_URL": tt.url, "JWT_SECRET": tt.secret}))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantInError) {
				t.Errorf("error %q does not mention %s", err, tt.wantInError)
			}
			if strings.Contains(err.Error(), "hunter2") {
				t.Error("error leaks a secret")
			}
		})
	}
}

func TestLoadSimMode(t *testing.T) {
	values := map[string]string{"DATABASE_URL": testURL, "JWT_SECRET": testSecret}
	for value, want := range map[string]string{"": "normal", "silent": "silent", "offline": "offline"} {
		values["SIM_MODE"] = value
		if cfg, err := Load(env(values)); err != nil || string(cfg.SimMode) != want {
			t.Errorf("%q: got %q, %v", value, cfg.SimMode, err)
		}
	}
	values["SIM_MODE"] = "broken"
	if _, err := Load(env(values)); err == nil {
		t.Error("an unknown mode was accepted")
	}
}

func TestLoadCozyLifeIP(t *testing.T) {
	values := map[string]string{"DATABASE_URL": testURL, "JWT_SECRET": testSecret}
	for value, ok := range map[string]bool{
		"": true, "192.168.1.20": true, "172.20.10.5": true,
		"8.8.8.8": false, "127.0.0.1": false, "169.254.169.254": false, "bulb.local": false,
	} {
		values["COZYLIFE_IP"] = value
		if _, err := Load(env(values)); (err == nil) != ok {
			t.Errorf("%q: got %v", value, err)
		}
	}
}
