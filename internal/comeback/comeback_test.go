package comeback

import (
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestMessageIsQuiet(t *testing.T) {
	m := Message()
	if !m.Flags.Has(discord.MessageFlagSuppressNotifications) {
		t.Error("the post sends a notification")
	}
	if m.AllowedMentions == nil || len(m.AllowedMentions.Parse) > 0 {
		t.Error("the post may ping")
	}
}

func TestEvery(t *testing.T) {
	for perDay, want := range map[int]time.Duration{
		1:       24 * time.Hour,
		50:      28*time.Minute + 48*time.Second,
		200:     7*time.Minute + 12*time.Second,
		500:     2*time.Minute + 52800*time.Millisecond,
		1000000: 2*time.Minute + 52800*time.Millisecond,
	} {
		if got := Every(perDay); got != want {
			t.Errorf("Every(%d) = %s, want %s", perDay, got, want)
		}
	}
}
