package duels

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestBar(t *testing.T) {
	tests := []struct {
		value int
		max   int
		want  string
	}{
		{0, 10, "▱▱▱▱▱▱▱▱▱▱"},
		{5, 10, "▰▰▰▰▰▱▱▱▱▱"},
		{10, 10, "▰▰▰▰▰▰▰▰▰▰"},
		{15, 10, "▰▰▰▰▰▰▰▰▰▰"},
		{7, 100, "▱▱▱▱▱▱▱▱▱▱"},
		{10, 100, "▰▱▱▱▱▱▱▱▱▱"},
		{3, 0, "▱▱▱▱▱▱▱▱▱▱"},
	}
	for _, tt := range tests {
		if got := Bar(tt.value, tt.max); got != tt.want {
			t.Errorf("Bar(%d, %d) = %q, want %q", tt.value, tt.max, got, tt.want)
		}
	}
}

func TestPrettyName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"petal_dash", "Petal Dash"},
		{"scythe_sweep", "Scythe Sweep"},
		{"semblance", "Semblance"},
		{"ice-armor", "Ice Armor"},
	}
	for _, tt := range tests {
		if got := prettyName(tt.in); got != tt.want {
			t.Errorf("prettyName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestChoiceLabel(t *testing.T) {
	_, cs := loadTestLibrary(t)
	ruby := cs["ruby"]

	label := choiceLabel(ruby, duel.Choice{Attack: "petal_dash"})
	if label != "Petal Dash" {
		t.Errorf("attack label = %q", label)
	}

	label = choiceLabel(ruby, duel.Choice{Semblance: true})
	if !strings.Contains(label, "Semblance") || !strings.Contains(label, "30") {
		t.Errorf("semblance label = %q, want the aura cost", label)
	}
}

func TestActiveDuelMessageHasJoinButton(t *testing.T) {
	d, _ := viewDuel(t)

	row, ok := JoinRow(d).(discord.ActionRowComponent)
	if !ok || len(row.Components) != 1 {
		t.Fatalf("JoinRow = %#v, want one button", JoinRow(d))
	}
	btn, ok := row.Components[0].(discord.ButtonComponent)
	if !ok {
		t.Fatalf("component = %#v, want a button", row.Components[0])
	}
	if btn.Label != "Join duel" || btn.CustomID != "/duel/"+d.ID.String()+"/join" {
		t.Errorf("button = %q %q", btn.Label, btn.CustomID)
	}
}

func TestActiveDuelEmbedHasNoLog(t *testing.T) {
	d, f := viewDuel(t, models.DuelChoices{"petal_dash", "nova_burst"})

	embed := FightEmbed(d, f, nil)
	if len(embed.Fields) != 0 {
		t.Errorf("fields = %v, want none", embed.Fields)
	}
	for _, bad := range []string{"uses", "takes", "__Turn"} {
		if strings.Contains(embed.Description, bad) {
			t.Errorf("description has event text %q: %s", bad, embed.Description)
		}
	}
	for _, want := range []string{"Turn 2", "<t:1700000000:R>", "▰"} {
		if !strings.Contains(embed.Description, want) {
			t.Errorf("description lacks %q: %s", want, embed.Description)
		}
	}
}

func TestMessageUpdateComponents(t *testing.T) {
	d, f := viewDuel(t)

	active := messageUpdate(d, f, nil, nil)
	if active.Components == nil || len(*active.Components) != 1 {
		t.Fatalf("active components = %v, want the Join row", active.Components)
	}

	for _, status := range []models.DuelStatus{models.DuelFinished, models.DuelDeclined, models.DuelExpired} {
		d.Status = status
		u := messageUpdate(d, nil, nil, nil)
		if u.Components == nil || len(*u.Components) != 1 {
			t.Errorf("%s components = %v, want the outcome container", status, u.Components)
		}
		b, err := json.Marshal(u)
		if err != nil {
			t.Fatal(err)
		}
		// The end statuses keep the card but drop the buttons: under V2 the
		// container goes out without rows, still carrying the flag.
		if !strings.Contains(string(b), fmt.Sprintf(`"flags":%d`, discord.MessageFlagIsComponentsV2)) {
			t.Errorf("%s json = %s, want the IS_COMPONENTS_V2 flag", status, b)
		}
		if strings.Contains(string(b), `"custom_id"`) {
			t.Errorf("%s json = %s, want no buttons left", status, b)
		}
	}

	d.Status = models.DuelPending
	if u := messageUpdate(d, nil, nil, nil); u.Components == nil || len(*u.Components) != 1 {
		t.Errorf("pending components = %v, want Accept/Decline", u.Components)
	}
}

func TestOutcomeHasRecapLine(t *testing.T) {
	d, _ := viewDuel(t)
	d.Status = models.DuelFinished

	var r Recap
	r.ClashesWon = [2]int{3, 1}
	r.BiggestHit.Side = 0
	r.BiggestHit.Attack = "petal_dash"
	r.BiggestHit.Amount = 84

	embed := OutcomeEmbed(d, nil, &r)
	if !strings.Contains(embed.Description, "Clashes won 3 to 1, biggest hit Petal Dash 84") {
		t.Errorf("description = %q", embed.Description)
	}

	r.BiggestHit.Amount = 0
	line := RecapLine(d, r)
	if line != "Clashes won 3 to 1" {
		t.Errorf("no-hit recap = %q", line)
	}

	if embed := OutcomeEmbed(d, nil, nil); strings.Contains(embed.Description, "Clashes won") {
		t.Errorf("nil recap still rendered a line: %q", embed.Description)
	}
}
