package app

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

// The Discord library logs whole gateway payloads at debug, and Identify and
// Resume carry the bot token: its logger must never pass debug through.
func TestDiscordLoggerDropsDebug(t *testing.T) {
	var buf bytes.Buffer
	base := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	l := discordLogger(base)
	if l.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("debug is enabled")
	}

	l.Debug("sending gateway message", "data", "token")
	l.With("name", "gateway").Debug("sending gateway message", "data", "token")
	l.Info("gateway connected")

	if out := buf.String(); strings.Contains(out, "token") || !strings.Contains(out, "gateway connected") {
		t.Errorf("got %q", out)
	}
}
