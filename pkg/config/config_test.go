package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewConfigUsesExplicitPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	confPath := filepath.Join(dir, "app.yml")
	if err := os.WriteFile(confPath, []byte("answer: 42\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg := NewConfig(confPath)
	if got := cfg.GetInt("answer"); got != 42 {
		t.Fatalf("answer = %d, want 42", got)
	}
}

func TestNewConfigPrefersAPP_CONF(t *testing.T) {
	dir := t.TempDir()
	defaultPath := filepath.Join(dir, "default.yml")
	overridePath := filepath.Join(dir, "override.yml")

	if err := os.WriteFile(defaultPath, []byte("name: default\n"), 0o600); err != nil {
		t.Fatalf("write default config: %v", err)
	}
	if err := os.WriteFile(overridePath, []byte("name: override\n"), 0o600); err != nil {
		t.Fatalf("write override config: %v", err)
	}

	t.Setenv("APP_CONF", overridePath)

	cfg := NewConfig(defaultPath)
	if got := cfg.GetString("name"); got != "override" {
		t.Fatalf("name = %q, want override", got)
	}
}

func TestGetConfigPanicsOnMissingFile(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for missing config file")
		}
	}()

	_ = getConfig(filepath.Join(t.TempDir(), "missing.yml"))
}

func TestDefaultConfigProvidesDefaults(t *testing.T) {
	t.Parallel()

	cfg := DefaultConfig()
	if got := cfg.GetString("http.host"); got != "0.0.0.0" {
		t.Fatalf("http.host = %q, want 0.0.0.0", got)
	}
	if got := cfg.GetInt("http.port"); got != 8200 {
		t.Fatalf("http.port = %d, want 8200", got)
	}
	if got := cfg.GetString("runtime.mode"); got != "local" {
		t.Fatalf("runtime.mode = %q, want local", got)
	}
	if got := cfg.GetString("auth.token"); got != "" {
		t.Fatalf("auth.token = %q, want empty", got)
	}
}

func TestNewConfigExpandsEnvValues(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "app.yml")
	if err := os.WriteFile(confPath, []byte("auth:\n  token: ${GOCONV_TOKEN}\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("GOCONV_TOKEN", "secret-token")

	cfg := NewConfig(confPath)
	if got := cfg.GetString("auth.token"); got != "secret-token" {
		t.Fatalf("auth.token = %q, want secret-token", got)
	}
}
