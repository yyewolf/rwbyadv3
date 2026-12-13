package duels

import (
	"reflect"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/duel"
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

func TestRender(t *testing.T) {
	names := [2]string{"Ruby", "Nora"}

	tests := []struct {
		name   string
		events []duel.Event
		want   []string
	}{
		{
			name:   "turn header",
			events: []duel.Event{{Kind: duel.EventTurn, Turn: 3}},
			want:   []string{"__Turn 3__"},
		},
		{
			name:   "action and damage",
			events: []duel.Event{{Kind: duel.EventAction, Actor: 0, Attack: "petal_dash"}, {Kind: duel.EventDamage, Actor: 0, Target: 1, Amount: 34, AuraDamage: 30, HealthDamage: 4}},
			want:   []string{"Ruby uses **Petal Dash**", "Nora takes **34** damage (30 aura, 4 health)"},
		},
		{
			name:   "dodge",
			events: []duel.Event{{Kind: duel.EventDodge, Actor: 1, Target: 0, Attack: "sniper_shot"}},
			want:   []string{"Nora dodges Sniper Shot!"},
		},
		{
			name:   "heal and aura",
			events: []duel.Event{{Kind: duel.EventHeal, Actor: 0, Target: 0, Amount: 12}, {Kind: duel.EventAura, Actor: 1, Target: 1, Amount: 9}, {Kind: duel.EventAura, Actor: 1, Target: 1, Amount: -5}},
			want:   []string{"Ruby heals **12**", "Nora gains **9** aura", "Nora loses **5** aura"},
		},
		{
			name:   "status lifecycle",
			events: []duel.Event{{Kind: duel.EventStatus, Actor: 1, Target: 1, Status: "guard", Amount: 40}, {Kind: duel.EventExpire, Actor: 1, Target: 1, Status: "guard"}},
			want:   []string{"Nora gains **Guard**", "Nora's Guard wears off"},
		},
		{
			name:   "stun, knockout and end",
			events: []duel.Event{{Kind: duel.EventStunned, Actor: 1}, {Kind: duel.EventKnockout, Actor: 0, Target: 1}, {Kind: duel.EventEnd}},
			want:   []string{"Nora is stunned!", "**Nora is knocked out!**", "The duel is over."},
		},
		{
			name:   "log passes through",
			events: []duel.Event{{Kind: duel.EventLog, Actor: 0, Text: "not enough aura for sniper_shot, used petal_dash instead"}},
			want:   []string{"not enough aura for sniper_shot, used petal_dash instead"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Render(tt.events, names)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Render() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLastLines(t *testing.T) {
	lines := []string{"a", "b", "c"}
	if got := lastLines(lines, 2); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Errorf("lastLines = %q", got)
	}
	if got := lastLines(lines, 5); !reflect.DeepEqual(got, lines) {
		t.Errorf("lastLines = %q", got)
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
