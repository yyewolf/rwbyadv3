package admin

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// maxNote keeps the admin's words to the player a short message, in
// characters.
const maxNote = 500

// tell queues the DM about a gift when the admin asked for one. gift is what
// the player got, how what to do with it ("" for nothing). It returns what to
// add to the admin's confirmation.
func (s *Service) tell(a Action, player *models.Player, gift, how string) string {
	if !a.Tell || s.deps.Jobs == nil {
		return ""
	}
	notifications.DispatchDm(s.deps.Jobs, player, notifications.DmCategoryGifts,
		discord.NewMessageCreate().WithEmbeds(
			discord.NewEmbed().
				WithTitle("You got a gift!").
				WithColor(s.deps.Config.App.BotColor).
				WithDescription(giftText(gift, a.Note, how)),
		))
	return " They will get a DM."
}

// giftText is the body of that DM: the gift, the admin's words, then how to
// use it.
func giftText(gift, note, how string) string {
	text := "**" + gift + "**"
	if note != "" {
		text += "\n\n" + note
	}
	if how != "" {
		text += "\n\n" + how
	}
	return text
}

// gift names the boxes for the player, with the card or the set they hold.
func (b Boxes) gift() string {
	switch {
	case b.CardID != "":
		return fmt.Sprintf("%s (%s)", b, cardName(b.CardID))
	case b.SetID != "":
		return fmt.Sprintf("%s (%s)", b, b.SetID)
	}
	return b.String()
}

// howToOpen points at the command that opens the boxes.
func (b Boxes) howToOpen() string {
	if b.Amount == 1 {
		return "Open it with `/open`."
	}
	return "Open them with `/open`."
}
