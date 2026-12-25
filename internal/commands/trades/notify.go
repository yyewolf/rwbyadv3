package trades

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
)

// DMNotifier tells players about their offers by direct message. It is
// injected into the trades Service, which cannot import the notifications.
type DMNotifier struct {
	Deps *deps.Deps
}

// Offered DMs the receiver of a new offer or counter, with a button that
// opens it in the Activity.
func (n *DMNotifier) Offered(ctx context.Context, t *models.Trade) {
	sender, err := n.Deps.DB.Players.Find(ctx, t.InitiatorID)
	if err != nil {
		slog.Warn("trade DM: could not load the sender", "err", err, "trade_id", t.ID)
		return
	}
	receiver, err := n.Deps.DB.Players.Find(ctx, t.ReceiverID)
	if err != nil {
		slog.Warn("trade DM: could not load the receiver", "err", err, "trade_id", t.ID)
		return
	}
	msg, rows := offeredMessage(t, sender.Username, n.avatarURL(t.InitiatorID))
	n.withColor(&msg)
	notifications.DispatchDm(n.Deps.Jobs, receiver, notifications.DmCategoryTrades, msg, notifications.MarshalComponents(rows)...)
}

// Closed DMs the sender when their offer was accepted, declined or failed.
func (n *DMNotifier) Closed(ctx context.Context, t *models.Trade) {
	msg, ok := closedMessage(t)
	if !ok {
		return
	}
	sender, err := n.Deps.DB.Players.Find(ctx, t.InitiatorID)
	if err != nil {
		slog.Warn("trade DM: could not load the sender", "err", err, "trade_id", t.ID)
		return
	}
	n.withColor(&msg)
	notifications.DispatchDm(n.Deps.Jobs, sender, notifications.DmCategoryTrades, msg)
}

// avatarURL is a player's Discord avatar, empty when it cannot be fetched:
// the DM then goes out without a picture rather than not at all.
func (n *DMNotifier) avatarURL(playerID string) string {
	if n.Deps.Client == nil {
		return ""
	}
	id, err := snowflake.Parse(playerID)
	if err != nil {
		return ""
	}
	user, err := n.Deps.Client.Rest.GetUser(id)
	if err != nil {
		slog.Warn("trade DM: could not load the sender's avatar", "err", err, "player_id", playerID)
		return ""
	}
	return user.EffectiveAvatarURL()
}

// withColor paints the message's embeds in the bot color.
func (n *DMNotifier) withColor(m *discord.MessageCreate) {
	if n.Deps.Config == nil {
		return
	}
	for i := range m.Embeds {
		m.Embeds[i] = m.Embeds[i].WithColor(n.Deps.Config.App.BotColor)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// side describes cards and Liens, "2 cards and 300 Liens".
func side(cards []string, liens int64) string {
	switch {
	case len(cards) > 0 && liens > 0:
		return fmt.Sprintf("%s and %d Liens", plural(len(cards), "card", "cards"), liens)
	case liens > 0:
		return fmt.Sprintf("%d Liens", liens)
	default:
		return plural(len(cards), "card", "cards")
	}
}

// offeredMessage is the DM for a new offer or counter, and its button row.
// The sender's avatar, when known, heads the embed so the receiver
// recognises them at a glance.
func offeredMessage(t *models.Trade, senderName, senderAvatar string) (discord.MessageCreate, []discord.LayoutComponent) {
	embed := discord.NewEmbed().
		WithTitle("New trade offer").
		WithDescription(fmt.Sprintf(
			"**%s** wants to trade.\nThey give: %s\nThey ask: %s",
			senderName, side(t.OfferCards, t.OfferLiens), side(t.ReceiveCards, t.ReceiveLiens),
		))
	if senderAvatar != "" {
		embed = embed.WithAuthor(senderName, "", senderAvatar).WithThumbnail(senderAvatar)
	}
	rows := []discord.LayoutComponent{
		discord.NewActionRow(discord.NewPrimaryButton("Open offer", openCustomID(t))),
	}
	return discord.NewMessageCreate().WithEmbeds(embed), rows
}

// closedMessage is the DM to the sender when their offer is answered. Only
// accepted, declined and failed offers send one.
func closedMessage(t *models.Trade) (discord.MessageCreate, bool) {
	embed := discord.NewEmbed()
	switch t.Status {
	case models.TradeAccepted:
		embed = embed.WithTitle("Trade accepted").
			WithDescription("Your trade offer was accepted. The cards and Liens have moved.")
	case models.TradeDeclined:
		embed = embed.WithTitle("Trade declined").
			WithDescription("Your trade offer was declined.")
	case models.TradeFailed:
		reason := "One side of the trade changed."
		if t.FailReason != nil && *t.FailReason != "" {
			reason = *t.FailReason
		}
		embed = embed.WithTitle("Trade failed").
			WithDescription("Your trade offer could not be completed: " + reason)
	default:
		return discord.MessageCreate{}, false
	}
	return discord.NewMessageCreate().WithEmbeds(embed), true
}
