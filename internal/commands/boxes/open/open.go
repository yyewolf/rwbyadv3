package open

import (
	"errors"
	"log/slog"
	"net/url"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

const (
	commandName        = "open"
	commandDescription = "Open a lootbox"

	componentId    = "/open/{player_id}/{kind}"
	componentIdFmt = "/open/%s/%s"
)

type openCommand struct {
	deps *deps.Deps
}

func OpenCommand(deps *deps.Deps) builder.Command {
	var cmd openCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Boxes",
		Create: discord.SlashCommandCreate{
			Name:        commandName,
			Description: commandDescription,
		},
		Handler: cmd.HandleCommand,
		Register: func(r handler.Router) {
			r.ButtonComponent(componentId, cmd.HandleInteraction)
		},
	}
}

func (cmd *openCommand) HandleCommand(event *handler.CommandEvent) error {
	currentPlayer, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithLootBoxes)
	if err != nil {
		return err
	}

	components := cmd.generator(currentPlayer)

	return event.CreateMessage(discord.NewMessageCreate().
		WithComponents(components...),
	)
}

func (cmd *openCommand) HandleInteraction(data discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	// Get route parameters. The kind is path-escaped in the custom id:
	// set names carry spaces and apostrophes.
	playerID := event.Vars["player_id"]
	kind, err := url.PathUnescape(event.Vars["kind"])
	if err != nil {
		return err
	}

	if playerID != event.User().ID.String() {
		return nil
	}

	// Acknowledge first: the transaction below can outlast the
	// interaction window, and the box may be gone by the time it lands.
	event.DeferUpdateMessage()

	res, err := lootbox.Open(event.Ctx, cmd.deps.DB, lootbox.OpenRequest{
		PlayerID:     event.User().ID.String(),
		Kind:         lootbox.Kind(kind),
		Count:        1,
		BackpackSize: cmd.deps.Config.App.BackpackSize,
		Now:          time.Now(),
	})
	switch {
	case errors.Is(err, lootbox.ErrNoBox):
		_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
			WithContent("You don't have any more of these loot boxes :(").
			WithEphemeral(true),
		)
		return err
	case errors.Is(err, lootbox.ErrNoSlots):
		_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
			WithContent("You don't have any available slots in your backpack :(").
			WithEphemeral(true),
		)
		return err
	}
	if err != nil {
		return err
	}

	newCard := res.Cards[0]

	slog.Info("new card created from lootbox", "card_string", newCard.FullString())

	embedFile, embed, _ := newCard.Message()
	embed.Footer = cmd.deps.Footer()

	_, err = event.CreateFollowupMessage(discord.NewMessageCreate().
		WithFiles(embedFile).
		WithEmbeds(embed),
	)
	if err != nil {
		slog.Error("error sending followup message", "err", err)
	}

	currentPlayer, err := cmd.deps.DB.Players.
		Where(ant.Eq(&models.Players.ID, event.User().ID.String())).
		Include(&models.Players.Lootboxes).
		Single(event.Ctx)
	if err == nil {
		event.UpdateInteractionResponse(
			discord.NewMessageUpdate().
				AddComponents(cmd.generator(currentPlayer)...),
		)
	}

	return err
}
