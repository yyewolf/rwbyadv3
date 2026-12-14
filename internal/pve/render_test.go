package pve

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func renderTestFight(t *testing.T) (*models.PveFight, *duel.Fight) {
	t.Helper()
	lib, _ := loadTestLibrary(t)
	fighters := []models.DuelFighter{
		{CardType: "ruby", Level: 10, IV: 50},
		{CardType: "beowolf", Level: 10, IV: 50},
	}
	fight, err := duels.BuildFight(lib, fighters, 42, nil)
	if err != nil {
		t.Fatal(err)
	}
	row := &models.PveFight{
		Status:   models.PveActive,
		Seed:     42,
		Fighters: ant.JSON[[]models.DuelFighter]{V: fighters},
	}
	return row, fight
}

// TestFightEmbedHasFighterFields: the active fight embed shows both fighters.
func TestFightEmbedHasFighterFields(t *testing.T) {
	row, fight := renderTestFight(t)

	embed := FightEmbed(row, fight, nil, nil)
	if len(embed.Fields) != 2 {
		t.Fatalf("embed has %d fields, want the 2 fighters", len(embed.Fields))
	}
}

// TestMessageUpdateCarriesEmbed: every status sends the embed, the active
// one with the Choose button, the finished one with an explicit empty list.
func TestMessageUpdateCarriesEmbed(t *testing.T) {
	row, fight := renderTestFight(t)

	active := messageUpdate(row, fight, nil, nil)
	if active.Embeds == nil || len(*active.Embeds) != 1 {
		t.Fatalf("active update embeds = %v, want 1", active.Embeds)
	}
	if active.Components == nil || len(*active.Components) != 1 {
		t.Fatalf("active update components = %v, want the Choose row", active.Components)
	}

	row.Status = models.PveFinished
	done := messageUpdate(row, nil, nil, nil)
	if done.Embeds == nil || len(*done.Embeds) != 1 {
		t.Fatalf("finished update embeds = %v, want 1", done.Embeds)
	}
	body, err := json.Marshal(done)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"components":[]`) {
		t.Fatalf("finished update = %s, want an explicit empty components list", body)
	}
}
