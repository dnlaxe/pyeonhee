package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFeatureGateDefaults(t *testing.T) {
	t.Setenv("PINS_ENABLED", "")
	t.Setenv("POSTING_ENABLED", "")

	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PinsEnabled {
		t.Fatal("PinsEnabled = true, want false by default")
	}
	if !cfg.PostingEnabled {
		t.Fatal("PostingEnabled = false, want true by default")
	}
}

func TestLoadFeatureGateEnvOverridesYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("pins_enabled: false\nposting_enabled: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PINS_ENABLED", "true")
	t.Setenv("POSTING_ENABLED", "false")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.PinsEnabled {
		t.Fatal("PinsEnabled = false, want true from env")
	}
	if cfg.PostingEnabled {
		t.Fatal("PostingEnabled = true, want false from env")
	}
}

func TestLoadRejectsInvalidBoolEnv(t *testing.T) {
	t.Setenv("POSTING_ENABLED", "flase")
	t.Setenv("PINS_ENABLED", "")

	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("expected error for invalid POSTING_ENABLED bool, got nil")
	}
}

func FuzzLoadYAML(f *testing.F) {
	f.Add([]byte("port: \"8080\"\npins_enabled: true\n"))
	f.Add([]byte(""))
	f.Add([]byte(":::not valid yaml:::"))

	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = Load(path)
	})
}
