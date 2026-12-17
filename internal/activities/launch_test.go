package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
)

type fakeResponder struct {
	cb    *discord.InteractionCallbackResponse
	err   error
	calls []discord.InteractionResponse
}

func (f *fakeResponder) CreateInteractionResponseWithCallback(_ snowflake.ID, _ string, r discord.InteractionResponse, _ ...rest.RequestOpt) (*discord.InteractionCallbackResponse, error) {
	f.calls = append(f.calls, r)
	return f.cb, f.err
}

type fakeStore struct {
	got []models.ActivityLaunch
	err error
}

func (f *fakeStore) RecordLaunch(_ context.Context, l *models.ActivityLaunch) error {
	f.got = append(f.got, *l)
	return f.err
}

func launched(id string) *discord.InteractionCallbackResponse {
	return &discord.InteractionCallbackResponse{Resource: &discord.InteractionCallbackResource{
		Type:             discord.InteractionResponseTypeLaunchActivity,
		ActivityInstance: &discord.InteractionCallbackActivityInstance{ID: id},
	}}
}

// interaction parses a real Discord payload, so Launch reads the same data
// the bot does.
func interaction(t *testing.T, payload string) discord.Interaction {
	t.Helper()
	i, err := discord.UnmarshalInteraction([]byte(payload))
	if err != nil {
		t.Fatalf("unmarshal interaction: %v", err)
	}
	return i
}

const inGuild = `{
	"id": "1000000000000000001", "type": 2,
	"application_id": "1000000000000000002", "token": "t", "version": 1,
	"guild_id": "1000000000000000003",
	"channel_id": "1000000000000000004",
	"channel": {"id": "1000000000000000004", "type": 0, "name": "general"},
	"member": {"user": {"id": "1000000000000000005", "username": "player", "discriminator": "0", "avatar": null}, "roles": [], "joined_at": "2024-01-01T00:00:00Z", "permissions": "0"},
	"data": {"id": "1000000000000000006", "name": "open", "type": 1}
}`

const inDM = `{
	"id": "1000000000000000001", "type": 2,
	"application_id": "1000000000000000002", "token": "t", "version": 1,
	"channel_id": "1000000000000000004",
	"channel": {"id": "1000000000000000004", "type": 1, "name": ""},
	"user": {"id": "1000000000000000005", "username": "player", "discriminator": "0", "avatar": null},
	"data": {"id": "1000000000000000006", "name": "open", "type": 1}
}`

// TestLaunchRecordsInstance: the launch is recorded under the instance
// Discord named, for the player, in the guild channel the command ran in.
func TestLaunchRecordsInstance(t *testing.T) {
	r := &fakeResponder{cb: launched("inst-1")}
	s := &fakeStore{}
	target := "42"

	err := Launch(t.Context(), r, s, nil, interaction(t, inGuild), models.ActivityLaunch{Kind: models.LaunchTrade, TargetID: &target})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0].Type != discord.InteractionResponseTypeLaunchActivity {
		t.Fatalf("responses = %+v, want one launch", r.calls)
	}
	if len(s.got) != 1 {
		t.Fatalf("%d launches recorded, want 1", len(s.got))
	}
	got := s.got[0]
	if got.InstanceID != "inst-1" || got.PlayerID != "1000000000000000005" || got.ChannelID != "1000000000000000004" ||
		got.Kind != models.LaunchTrade || got.TargetID == nil || *got.TargetID != "42" || got.Landed || got.CreatedAt.IsZero() {
		t.Fatalf("recorded %+v", got)
	}
}

// TestLaunchInDMHasNoChannel: a DM has no guild, so nothing gets announced.
func TestLaunchInDMHasNoChannel(t *testing.T) {
	s := &fakeStore{}
	if err := Launch(t.Context(), &fakeResponder{cb: launched("inst-1")}, s, nil, interaction(t, inDM), models.ActivityLaunch{Kind: models.LaunchBoxes}); err != nil {
		t.Fatal(err)
	}
	if len(s.got) != 1 || s.got[0].ChannelID != "" {
		t.Fatalf("recorded %+v, want one launch without a channel", s.got)
	}
}

// TestLaunchFallsBackToInteractionInstance: the instance id may come on
// the callback's interaction instead of its resource.
func TestLaunchFallsBackToInteractionInstance(t *testing.T) {
	s := &fakeStore{}
	cb := &discord.InteractionCallbackResponse{Interaction: discord.InteractionCallback{ActivityInstanceID: "inst-2"}}
	if err := Launch(t.Context(), &fakeResponder{cb: cb}, s, nil, interaction(t, inDM), models.ActivityLaunch{Kind: models.LaunchBoxes}); err != nil {
		t.Fatal(err)
	}
	if len(s.got) != 1 || s.got[0].InstanceID != "inst-2" {
		t.Fatalf("recorded %+v, want inst-2", s.got)
	}
}

// TestLaunchWithoutInstanceRecordsNothing: with no instance named, the
// Activity still launches, and lands on its default view.
func TestLaunchWithoutInstanceRecordsNothing(t *testing.T) {
	s := &fakeStore{}
	if err := Launch(t.Context(), &fakeResponder{cb: &discord.InteractionCallbackResponse{}}, s, nil, interaction(t, inDM), models.ActivityLaunch{Kind: models.LaunchBoxes}); err != nil {
		t.Fatal(err)
	}
	if len(s.got) != 0 {
		t.Fatalf("recorded %+v, want nothing", s.got)
	}
}

// TestLaunchErrors: a failed response fails the command; a failed record
// does not, since the Activity is already launching.
func TestLaunchErrors(t *testing.T) {
	boom := errors.New("boom")
	s := &fakeStore{}
	if err := Launch(t.Context(), &fakeResponder{err: boom}, s, nil, interaction(t, inDM), models.ActivityLaunch{Kind: models.LaunchBoxes}); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if len(s.got) != 0 {
		t.Fatal("recorded a launch Discord refused")
	}

	if err := Launch(t.Context(), &fakeResponder{cb: launched("i")}, &fakeStore{err: boom}, nil, interaction(t, inDM), models.ActivityLaunch{Kind: models.LaunchBoxes}); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}

// TestLaunchCounts: a launch Discord accepted counts as an activity_launch
// under its kind; a refused one does not.
func TestLaunchCounts(t *testing.T) {
	u := monitor.NewUsage(nil)
	s := &fakeStore{}

	if err := Launch(t.Context(), &fakeResponder{cb: launched("inst-1")}, s, u, interaction(t, inGuild), models.ActivityLaunch{Kind: models.LaunchTrade}); err != nil {
		t.Fatal(err)
	}
	if got := u.Pending(); got["activity_launch "+models.LaunchTrade] != 1 {
		t.Fatalf("pending = %v, want one activity_launch %s", got, models.LaunchTrade)
	}

	if err := Launch(t.Context(), &fakeResponder{err: errors.New("refused")}, s, u, interaction(t, inDM), models.ActivityLaunch{Kind: models.LaunchBoxes}); err == nil {
		t.Fatal("err = nil, want the refusal")
	}
	if got := u.Pending(); len(got) != 1 {
		t.Fatalf("pending = %v, want the trade launch only", got)
	}
}
