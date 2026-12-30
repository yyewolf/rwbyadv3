package commands

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"

	"github.com/yyewolf/rwbyadv3/internal/builder"
)

var instant = []time.Duration{0, 0, 0}

func restErr(status int) error {
	return &rest.Error{Response: &http.Response{StatusCode: status}, Message: http.StatusText(status)}
}

func TestSyncRetriesTransientFailures(t *testing.T) {
	cmds := []builder.Command{slash(discord.SlashCommandCreate{Name: "a", Description: "d"})}
	failures := []error{errors.New("connection reset"), restErr(http.StatusBadGateway), restErr(http.StatusTooManyRequests)}
	calls := 0
	set := func(c []discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error) {
		calls++
		if calls <= len(failures) {
			return nil, failures[calls-1]
		}
		return nil, nil
	}
	if _, err := syncWith(context.Background(), cmds, set, instant); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatalf("want 4 calls (3 failures then success), got %d", calls)
	}
}

func TestSyncGivesUpAfterTheBackoff(t *testing.T) {
	calls := 0
	set := func([]discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error) {
		calls++
		return nil, errors.New("down")
	}
	if _, err := syncWith(context.Background(), nil, set, instant); err == nil {
		t.Fatal("want an error")
	}
	if calls != len(instant)+1 {
		t.Fatalf("want %d calls, got %d", len(instant)+1, calls)
	}
}

func TestSyncDoesNotRetryARefusedPayload(t *testing.T) {
	calls := 0
	set := func([]discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error) {
		calls++
		return nil, restErr(http.StatusBadRequest)
	}
	if _, err := syncWith(context.Background(), nil, set, instant); err == nil {
		t.Fatal("want an error")
	}
	if calls != 1 {
		t.Fatalf("a 400 must not be retried, got %d calls", calls)
	}
}

func TestSyncStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	set := func([]discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error) {
		return nil, errors.New("down")
	}
	if _, err := syncWith(ctx, nil, set, []time.Duration{time.Hour}); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestSyncSendsOnlyValidCommands(t *testing.T) {
	cmds := []builder.Command{
		slash(discord.SlashCommandCreate{Name: "good", Description: "d"}),
		slash(discord.SlashCommandCreate{Name: "Bad", Description: "d"}),
	}
	var sent []string
	set := func(c []discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error) {
		for _, create := range c {
			sent = append(sent, create.CommandName())
		}
		return nil, nil
	}
	if _, err := syncWith(context.Background(), cmds, set, instant); err != nil {
		t.Fatal(err)
	}
	if strings.Join(sent, ",") != "good" {
		t.Fatalf("want only good sent, got %v", sent)
	}
}

func TestMentionsCoverGroupsAndSubcommands(t *testing.T) {
	var cmd discord.SlashCommand
	raw := `{"id":"42","type":1,"name":"shop","description":"d","options":[
		{"type":2,"name":"box","description":"d","options":[
			{"type":1,"name":"buy","description":"d"},
			{"type":1,"name":"sell","description":"d"}]},
		{"type":1,"name":"list","description":"d"}]}`
	if err := json.Unmarshal([]byte(raw), &cmd); err != nil {
		t.Fatal(err)
	}

	got := Mentions([]discord.ApplicationCommand{cmd})
	want := map[string]string{
		"shop":          "</shop:42>",
		"shop box":      "</shop box:42>",
		"shop box buy":  "</shop box buy:42>",
		"shop box sell": "</shop box sell:42>",
		"shop list":     "</shop list:42>",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q: want %q, got %q", k, v, got[k])
		}
	}
}

func TestKeepEntryPointsPreservesTheActivityLauncher(t *testing.T) {
	var existing discord.EntryPointCommand
	raw := `{"id":"1","application_id":"2","type":4,"name":"launch","handler":2,"integration_types":[0,1],"contexts":[0,1,2]}`
	if err := json.Unmarshal([]byte(raw), &existing); err != nil {
		t.Fatal(err)
	}
	creates := []discord.ApplicationCommandCreate{discord.SlashCommandCreate{Name: "a", Description: "d"}}

	got := keepEntryPoints(creates, []discord.ApplicationCommand{existing, discord.SlashCommand{}})
	if len(got) != 2 {
		t.Fatalf("want the slash command plus the entry point, got %d", len(got))
	}
	ep, ok := got[1].(discord.EntryPointCommandCreate)
	if !ok || ep.Name != "launch" || ep.Handler != discord.EntryPointCommandHandlerTypeDiscordLaunchActivity || len(ep.Contexts) != 3 {
		t.Fatalf("entry point not carried over: %#v", got[1])
	}
}

func TestKeepEntryPointsDefersToADefinedEntryPoint(t *testing.T) {
	creates := []discord.ApplicationCommandCreate{discord.EntryPointCommandCreate{Name: "mine"}}
	existing := []discord.ApplicationCommand{discord.EntryPointCommand{}}
	if got := keepEntryPoints(creates, existing); len(got) != 1 {
		t.Fatalf("want only the defined entry point, got %d", len(got))
	}
}

func TestPublicLeavesOutAdminAndInvalidCommands(t *testing.T) {
	admin := slash(discord.SlashCommandCreate{Name: "admin", Description: "d"})
	admin.Menu = "Admin"
	got := Public([]builder.Command{
		slash(discord.SlashCommandCreate{Name: "good", Description: "d"}),
		slash(discord.SlashCommandCreate{Name: "Bad", Description: "d"}),
		admin,
	})
	if len(got) != 1 || got[0].Name != "good" {
		t.Fatalf("want only good, got %v", got)
	}
}
