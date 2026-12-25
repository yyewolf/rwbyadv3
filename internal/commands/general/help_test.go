package general

import (
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

func menus() []builder.Menu {
	return []builder.Menu{{Name: "General", Emoji: discord.Emoji{Name: "📘"}}}
}

func testCommand() builder.Command {
	return HelpCommand(
		&deps.Deps{},
		func() []builder.Command { return nil },
		menus,
	)
}

// The select menu custom id the command renders must start with a slash:
// disgo's mux silently drops component interactions whose path does not,
// before any handler or middleware runs. It must also match the pattern the
// command registers on the router.
func TestSelectMenuRoutesToHandler(t *testing.T) {
	cmd := testCommand()

	mux := handler.New()
	cmd.Register(mux)

	c := &helpCommand{deps: &deps.Deps{}, commands: func() []builder.Command { return nil }, menus: menus}
	comps := c.GetSelect("General")
	row, ok := comps[0].(discord.ActionRowComponent)
	if !ok || len(row.Components) != 1 {
		t.Fatalf("component = %#v, want a one-select row", comps[0])
	}
	sel, ok := row.Components[0].(discord.StringSelectMenuComponent)
	if !ok {
		t.Fatalf("row holds %T, want a string select menu", row.Components[0])
	}

	if !strings.HasPrefix(sel.CustomID, "/") {
		t.Errorf("custom id = %q, must start with / or the mux drops it", sel.CustomID)
	}
	if !mux.Match(sel.CustomID, discord.InteractionTypeComponent, int(discord.ComponentTypeStringSelectMenu)) {
		t.Errorf("custom id %q does not match the registered routes", sel.CustomID)
	}
}
