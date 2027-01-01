package comeback

import (
	"testing"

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
