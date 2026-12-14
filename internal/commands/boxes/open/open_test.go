package open

import (
	"context"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/handler"
)

// event builds a real /open CommandEvent from a Discord interaction
// payload, so intentChannel sees the same parsed data the bot does.
func event(t *testing.T, payload string) *handler.CommandEvent {
	t.Helper()

	i, err := discord.UnmarshalInteraction([]byte(payload))
	if err != nil {
		t.Fatalf("unmarshal interaction: %v", err)
	}
	aci, ok := i.(discord.ApplicationCommandInteraction)
	if !ok {
		t.Fatalf("interaction is %T, want ApplicationCommandInteraction", i)
	}

	return &handler.CommandEvent{
		ApplicationCommandInteractionCreate: &events.ApplicationCommandInteractionCreate{
			ApplicationCommandInteraction: aci,
		},
		Ctx: context.Background(),
	}
}

// TestIntentChannel: the announce channel is the channel /open ran in.
// A DM has no guild, so there the channel is empty and nothing gets
// announced.
func TestIntentChannel(t *testing.T) {
	inGuild := event(t, `{
		"id": "1000000000000000001", "type": 2,
		"application_id": "1000000000000000002", "token": "t", "version": 1,
		"guild_id": "1000000000000000003",
		"channel_id": "1000000000000000004",
		"channel": {"id": "1000000000000000004", "type": 0, "name": "general"},
		"user": {"id": "1000000000000000005", "username": "player", "discriminator": "0", "avatar": null},
		"data": {"id": "1000000000000000006", "name": "open", "type": 1}
	}`)
	if got, want := intentChannel(inGuild), "1000000000000000004"; got != want {
		t.Fatalf("intentChannel(guild interaction) = %q, want %q", got, want)
	}

	inDM := event(t, `{
		"id": "1000000000000000001", "type": 2,
		"application_id": "1000000000000000002", "token": "t", "version": 1,
		"channel_id": "1000000000000000004",
		"channel": {"id": "1000000000000000004", "type": 1, "name": ""},
		"user": {"id": "1000000000000000005", "username": "player", "discriminator": "0", "avatar": null},
		"data": {"id": "1000000000000000006", "name": "open", "type": 1}
	}`)
	if got := intentChannel(inDM); got != "" {
		t.Fatalf("intentChannel(dm interaction) = %q, want empty", got)
	}
}
