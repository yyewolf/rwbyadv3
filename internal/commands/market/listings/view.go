package listings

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

func (l *Listings) View(event *handler.CommandEvent) error {
	embed, buttons, err := l.page(event.Ctx, event.User(), 0)
	if err != nil {
		return err
	}
	return ui.Reply(event, embed, buttons)
}

func (l *Listings) Turn(_ discord.ButtonInteractionData, event *handler.ComponentEvent) error {
	if ok, err := ui.OwnsMenu(event, event.Vars["player_id"]); !ok {
		return err
	}

	page, _ := strconv.Atoi(event.Vars["page"])

	embed, buttons, err := l.page(event.Ctx, event.User(), ui.Turn(page, event.Vars["action"]))
	if err != nil {
		return err
	}

	return event.UpdateMessage(embedv2.ApplyUpdate(discord.NewMessageUpdate().AddEmbeds(embed).AddComponents(buttons)))
}

// page renders one page of a player's listings, numbered as
// /market listings remove takes them.
func (l *Listings) page(ctx context.Context, user discord.User, index int) (discord.Embed, discord.LayoutComponent, error) {
	playerID := user.ID.String()
	mine := l.deps.DB.Listings.Where(ant.Eq(&models.Listings.PlayerID, playerID))

	count, err := mine.Count(ctx)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	p := ui.Paginate(int(count), index)

	listings, err := mine.
		OrderBy(&models.Listings.CreatedAt).
		Offset(p.Lo).
		Limit(ui.PerPage).
		IncludeOne(&models.Listings.Card).
		All(ctx)
	if err != nil {
		return discord.Embed{}, nil, err
	}

	field := discord.EmbedField{Name: fmt.Sprintf("Listings (%s) :", p.Label())}
	for i, listing := range listings {
		field.Value += fmt.Sprintf("`N°%d | %d Ⱡ | %s`\n", p.Lo+i+1, listing.Price, listing.Card.PartialString())
	}
	if len(listings) == 0 {
		field.Name = "Listings :"
		field.Value = "You are not selling anything. Sell a card with " + l.deps.CommandMention("market listings add") + "."
	}

	embed := ui.Embed(l.deps, user.EffectiveName()+"'s listings :").AddFields(field)

	buttons := ui.PageButtons(func(action string) string {
		return fmt.Sprintf("/listings/%s/%d/%s", playerID, p.Index, action)
	})

	return embed, buttons, nil
}
