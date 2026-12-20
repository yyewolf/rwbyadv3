package auctions

import (
	"context"
	"fmt"
	"strconv"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func (a *Auctions) View(event *handler.CommandEvent) error {
	embed, buttons, err := a.page(event.Ctx, event.User(), 0)
	if err != nil {
		return err
	}
	return ui.Reply(event, embed, buttons)
}

func (a *Auctions) Turn(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	if ok, err := ui.OwnsMenu(event, event.Vars["player_id"]); !ok {
		return err
	}

	page, _ := strconv.Atoi(event.Vars["page"])

	embed, buttons, err := a.page(event.Ctx, event.User(), ui.Turn(page, event.Vars["action"]))
	if err != nil {
		return err
	}

	return event.UpdateMessage(embedv2.ApplyUpdate(discord.NewMessageUpdate().AddEmbeds(embed).AddComponents(buttons)))
}

// page renders one page of a player's running auctions, the soonest to end
// first, with the best bid so far.
func (a *Auctions) page(ctx context.Context, user discord.User, index int) (discord.Embed, discord.LayoutComponent, error) {
	playerID := user.ID.String()
	mine := a.deps.DB.Auctions.Where(ant.Eq(&models.Auctions.PlayerID, playerID))

	count, err := mine.Count(ctx)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	p := ui.Paginate(int(count), index)

	auctions, err := mine.
		OrderBy(&models.Auctions.EndsAt).
		Offset(p.Lo).
		Limit(ui.PerPage).
		IncludeOne(&models.Auctions.Card).
		Include(&models.Auctions.Bids, func(q *ant.Query[models.AuctionBid]) *ant.Query[models.AuctionBid] {
			return q.OrderByDesc(&models.AuctionBids.Price)
		}).
		All(ctx)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	field := discord.EmbedField{Name: fmt.Sprintf("Auctions (%s) :", p.Label())}
	for i, auction := range auctions {
		field.Value += fmt.Sprintf("`N°%d | %d Ⱡ | %s` ends <t:%d:R>\n",
			p.Lo+i+1, auction.GetPrice(), auction.Card.PartialString(), auction.EndsAt.Unix())
	}
	if len(auctions) == 0 {
		field.Name = "Auctions :"
		field.Value = "You have no running auction. Start one with " + a.deps.CommandMention("market auctions add") + "."
	}

	embed := ui.Embed(a.deps, user.EffectiveName()+"'s auctions :").AddFields(field)

	buttons := ui.PageButtons(func(action string) string {
		return fmt.Sprintf(pageFormat, playerID, p.Index, action)
	})

	return embed, buttons, nil
}
