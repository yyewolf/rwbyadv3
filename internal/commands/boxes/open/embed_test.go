package open

import (
	"net/url"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// collectButtons flattens the generator's rows back into buttons.
func collectButtons(t *testing.T, rows []discord.LayoutComponent) []discord.ButtonComponent {
	t.Helper()

	var buttons []discord.ButtonComponent
	for _, row := range rows {
		actionRow, ok := row.(discord.ActionRowComponent)
		if !ok {
			t.Fatalf("row is %T, want ActionRowComponent", row)
		}
		for _, c := range actionRow.Components {
			button, ok := c.(discord.ButtonComponent)
			if !ok {
				t.Fatalf("component is %T, want ButtonComponent", c)
			}
			buttons = append(buttons, button)
		}
	}

	return buttons
}

// TestGeneratorButtons: the shelf is the three tiers plus one button per
// held set, and a set button's custom id round-trips through the
// unescape the handler does — set names carry spaces and apostrophes.
func TestGeneratorButtons(t *testing.T) {
	setID := "White Fang"
	cmd := &openCommand{}
	player := &models.Player{
		ID: "42",
		Lootboxes: []models.LootBox{
			{PlayerID: "42", Type: models.LootBoxClassic},
			{PlayerID: "42", Type: models.LootBoxClassic},
			{PlayerID: "42", Type: models.LootBoxSpecial, SetID: &setID},
		},
	}

	buttons := collectButtons(t, cmd.generator(player))
	if len(buttons) != 4 {
		t.Fatalf("%d buttons, want 4: classic, rare, special and the held set", len(buttons))
	}

	var setCustomID string
	for _, b := range buttons {
		if b.Label == "1 White Fang boxes" {
			setCustomID = b.CustomID
		}
	}
	if setCustomID == "" {
		t.Fatalf("no White Fang button among %+v", buttons)
	}

	raw := strings.TrimPrefix(setCustomID, "/open/42/")
	kind, err := url.PathUnescape(raw)
	if err != nil {
		t.Fatalf("unescape %q: %v", raw, err)
	}
	want := lootbox.KindOf(&models.LootBox{Type: models.LootBoxSpecial, SetID: &setID})
	if lootbox.Kind(kind) != want {
		t.Fatalf("custom id %q unescapes to kind %q, want %q", setCustomID, kind, want)
	}
}
