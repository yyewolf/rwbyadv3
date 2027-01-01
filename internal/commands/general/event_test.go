package general

import (
	"testing"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/hunts"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestVoteMenuIsRouted: the menu of an announcement reaches the handler, and
// lets a player pick as many teams as there are goals.
func TestVoteMenuIsRouted(t *testing.T) {
	h := &models.Hunt{
		ID: uuid.New(), Status: models.HuntVoting,
		Teams: ant.JSON[[]string]{V: []string{"A", "B", "C"}}, Goals: ant.JSON[[]int]{V: []int{1, 2}},
	}
	menu := hunts.VoteMenu(h)[0].(discord.ActionRowComponent).Components[0].(discord.StringSelectMenuComponent)
	if menu.MaxValues != 2 || len(menu.Options) != 3 {
		t.Errorf("menu takes %d of %d teams", menu.MaxValues, len(menu.Options))
	}
	mux := handler.New()
	EventCommand(&deps.Deps{}).Register(mux)
	if !mux.Match(menu.CustomID, discord.InteractionTypeComponent, int(discord.ComponentTypeStringSelectMenu)) {
		t.Errorf("no route takes %q", menu.CustomID)
	}
}
