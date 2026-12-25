package inventory

import (
	"fmt"
	"strings"
	"testing"

	"uuid"

	"github.com/disgoorg/disgo/discord"

	"github.com/yyewolf/rwbyadv3/internal/buffs"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// loadCards points the card library at one definition, so the views compute
// real stats, and restores the library when the test ends.
func loadCards(t *testing.T) {
	t.Helper()
	cards.Cards = map[string]*cards.Card{
		"ruby": {
			ID:        "ruby",
			Name:      "Ruby Rose",
			Type:      cards.CardTypeCharacter,
			BaseStats: cards.BaseStats{Health: 120, Aura: 90, Armor: 12, Damage: 45, Healing: 20, Speed: 15},
		},
	}
	t.Cleanup(func() { cards.Cards = nil })
}

// viewButton digs the view's single button out of its action row.
func viewButton(t *testing.T, row discord.LayoutComponent) discord.ButtonComponent {
	t.Helper()
	actionRow, ok := row.(discord.ActionRowComponent)
	if !ok {
		t.Fatalf("row is %T, want discord.ActionRowComponent", row)
	}
	if len(actionRow.Components) != 1 {
		t.Fatalf("row carries %d components, want 1", len(actionRow.Components))
	}
	button, ok := actionRow.Components[0].(discord.ButtonComponent)
	if !ok {
		t.Fatalf("button is %T, want discord.ButtonComponent", actionRow.Components[0])
	}
	return button
}

// shown joins the embed's fields into one string to search.
func shown(t *testing.T, embed discord.Embed) string {
	t.Helper()
	var parts []string
	for _, field := range embed.Fields {
		parts = append(parts, field.Name+"\n"+field.Value)
	}
	return strings.Join(parts, "\n")
}

// TestBuffEmbed pins the view of a card the player can pay to buff: the
// rarity with its plusses, the stats the next buff would raise, and the
// confirm button carrying the buff count the view was drawn at.
func TestBuffEmbed(t *testing.T) {
	loadCards(t)

	card := &models.Card{CardType: "ruby", Level: 50, Rarity: 2, Buffs: 1, IndividualValue: 80}
	before := cards.ComputeStats(card.Primitive(), card.Level, card.EffectiveIV(), card.Rarity, card.Buffs)
	after := cards.ComputeStats(card.Primitive(), card.Level, card.EffectiveIV(), card.Rarity, card.Buffs+1)

	embed, row := buffView(card, 10)

	if embed.Title != "Ruby Rose" {
		t.Errorf("title = %q, want %q", embed.Title, "Ruby Rose")
	}

	for _, want := range []string{
		"♡ Rare+",
		fmt.Sprintf("Health : %d → %d", before.Health, after.Health),
		fmt.Sprintf("Damage : %d → %d", before.Damage, after.Damage),
		fmt.Sprintf("Aura : %d → %d", before.Aura, after.Aura),
	} {
		if !strings.Contains(shown(t, embed), want) {
			t.Errorf("view is missing %q, got:\n%s", want, shown(t, embed))
		}
	}

	button := viewButton(t, row)
	if want := "Buff (6 ✨)"; button.Label != want {
		t.Errorf("label = %q, want %q", button.Label, want)
	}
	if button.Disabled {
		t.Error("button is disabled, want enabled")
	}
	if want := "/buff-card/" + card.ID.String() + "/apply/1"; button.CustomID != want {
		t.Errorf("custom id = %q, want %q", button.CustomID, want)
	}
}

// TestBuffEmbedFullyBuffed pins the view at the cap: no offer at any price.
func TestBuffEmbedFullyBuffed(t *testing.T) {
	loadCards(t)

	card := &models.Card{CardType: "ruby", Level: 50, Rarity: 2, Buffs: buffs.MaxBuffs, IndividualValue: 80}

	embed, row := buffView(card, 10)

	if want := "♡ Rare+++"; !strings.Contains(shown(t, embed), want) {
		t.Errorf("view is missing %q, got:\n%s", want, shown(t, embed))
	}

	button := viewButton(t, row)
	if want := "Fully buffed"; button.Label != want {
		t.Errorf("label = %q, want %q", button.Label, want)
	}
	if !button.Disabled {
		t.Error("button is enabled, want disabled")
	}

	// At the cap there is no next buff, so the stats show no promise.
	if strings.Contains(shown(t, embed), "→") {
		t.Errorf("a fully buffed card shows a next buff's stats:\n%s", shown(t, embed))
	}
	if want := "You have **10** ✨"; !strings.Contains(shown(t, embed), want) {
		t.Errorf("view is missing the Dust balance %q, got:\n%s", want, shown(t, embed))
	}
}

// TestBuffEmbedNotEnoughDust pins the view when the player cannot pay: the
// button says how far off they are instead of offering a price.
func TestBuffEmbedNotEnoughDust(t *testing.T) {
	loadCards(t)

	card := &models.Card{CardType: "ruby", Level: 50, Rarity: 2, Buffs: 1, IndividualValue: 80}

	_, row := buffView(card, 2)

	button := viewButton(t, row)
	if want := "You need 4 more Dust crystals"; button.Label != want {
		t.Errorf("label = %q, want %q", button.Label, want)
	}
	if !button.Disabled {
		t.Error("button is enabled, want disabled")
	}
}

// TestBuffEmbedNeedsOneCrystal pins the singular copy: one crystal short.
func TestBuffEmbedNeedsOneCrystal(t *testing.T) {
	loadCards(t)

	card := &models.Card{CardType: "ruby", Level: 50, Rarity: 2, Buffs: 0, IndividualValue: 80}

	_, row := buffView(card, 2)

	button := viewButton(t, row)
	if want := "You need 1 more Dust crystal"; button.Label != want {
		t.Errorf("label = %q, want %q", button.Label, want)
	}
}

// TestViewButtonID pins the custom id of the Buff button /info shows.
func TestViewButtonID(t *testing.T) {
	id := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	if want := "/buff-card/" + id.String() + "/view"; ViewButtonID(id) != want {
		t.Errorf("ViewButtonID = %q, want %q", ViewButtonID(id), want)
	}
}
