package env

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/values"
)

func TestLogLevelByMode(t *testing.T) {
	cases := map[values.Mode]slog.Level{
		values.Dev:     slog.LevelDebug,
		values.Preprod: slog.LevelDebug,
		values.Prod:    slog.LevelInfo,
		values.Unset:   slog.LevelInfo, // Unset never reaches this in main; safe default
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
	if cfg.Mode != values.Prod {
		t.Errorf("Load().Mode = %q, want %q", cfg.Mode, values.Prod)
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
