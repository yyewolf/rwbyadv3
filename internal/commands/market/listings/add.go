package listings

import (
	"errors"

	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/commands/inventory/cardref"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func (l *Listings) Add(event *handler.CommandEvent) error {
	currentPlayer, err := l.deps.DB.LoadPlayer(event.Ctx, event.User().ID)
	if err != nil {
		return err
	}

	data := event.SlashCommandInteractionData()

	card, err := cardref.Find(event.Ctx, l.deps.DB, currentPlayer.ID, data.String("card"))
	if msg, ok := cardref.Explain(err); ok {
		return event.CreateMessage(ui.Ephemeral(msg))
	}
	if err != nil {
		return err
	}

	_, err = l.market.List(event.Ctx, currentPlayer, card, int64(data.Int("price")))
	if errors.Is(err, models.ErrCardUnavailable) {
		return event.CreateMessage(ui.Ephemeral("Sorry, you do not have this card available anymore..."))
	}
	if err != nil {
		return err
	}

	return event.CreateMessage(ui.Ephemeral(
		"**" + card.FullString() + "** is on the market. Take it back with " +
			l.deps.CommandMention("market listings remove") + "."))
}
