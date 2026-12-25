package env

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLogLevelByMode(t *testing.T) {
	cases := map[Mode]slog.Level{
		Dev:     slog.LevelDebug,
		Preprod: slog.LevelDebug,
		Prod:    slog.LevelInfo,
		Unset:   slog.LevelInfo, // Unset never reaches this in main; safe default
	}
	for mode, want := range cases {
		cfg := &Config{Mode: mode}
		if got := cfg.LogLevel(); got != want {
			t.Errorf("LogLevel() for mode %q = %v, want %v", mode, got, want)
		}
	}
}

func TestLoadReturnsConfig(t *testing.T) {
	t.Setenv("MODE", "prod")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.Mode != Prod {
		t.Errorf("Load().Mode = %q, want %q", cfg.Mode, Prod)
	}
}

func TestLoadRejectsUnknownMode(t *testing.T) {
	t.Setenv("MODE", "bogus")
	_, err := Load()
	if err == nil {
		t.Fatal("Load() expected an error for unknown MODE, got nil")
	}
	if !strings.Contains(err.Error(), "MODE is not set") {
		t.Errorf("Load() error = %q, want message containing %q", err.Error(), "MODE is not set")
	}
}
