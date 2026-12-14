package trades

import (
	"context"
	"fmt"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/web/api"
	"github.com/yyewolf/rwbyadv3/web/session"
)

type CreateTradeRequest struct {
	Offer   []string `json:"offer" required:"false" nullable:"true" doc:"IDs of the cards given away"`
	Receive []string `json:"receive" required:"false" nullable:"true" doc:"IDs of the cards asked for"`
}

type CreateTradeInput struct {
	PlayerInput
	Body CreateTradeRequest
}

// maxOpenTrades is how many trades a player may have offered at once.
const maxOpenTrades = 5

func stringListToUUIDList(strs []string) ([]uuid.UUID, error) {
	var uuids []uuid.UUID
	for _, str := range strs {
		uuid, err := uuid.Parse(str)
		if err != nil {
			return nil, err
		}
		uuids = append(uuids, uuid)
	}
	return uuids, nil
}

func discordTradeMessage(offer []*models.Card, receive []*models.Card, recipient bool) (discord.MessageCreate, []discord.UnmarshalComponent) {
	var fields []discord.EmbedField
	var components []discord.UnmarshalComponent

	if len(offer) > 0 {
		offerField := discord.EmbedField{
			Name: "You will lose :",
		}
		for _, card := range offer {
			offerField.Value += fmt.Sprintf("`%s`", card.FullString()) + "\n"
		}
		fields = append(fields, offerField)
	}

	if len(receive) > 0 {
		receiveField := discord.EmbedField{
			Name: "You will receive :",
		}
		for _, card := range receive {
			receiveField.Value += fmt.Sprintf("`%s`", card.FullString()) + "\n"
		}
		fields = append(fields, receiveField)
	}

	title := "Trade Request Sent"
	description := "You have sent a trade request"
	if recipient {
		title = "Trade Request Received"
		description = "You have received a trade request"
	}

	msg := discord.NewMessageCreate().
		AddEmbeds(
			discord.NewEmbed().
				WithTitle(title).
				WithDescription(description).
				WithColor(0x00FF00).
				AddFields(fields...),
		)

	if recipient {
		row := discord.NewActionRow(
			discord.NewPrimaryButton("Accept Trade", "accept_trade").
				WithEmoji(discord.ComponentEmoji{Name: "✅"}),
			discord.NewDangerButton("Decline Trade", "decline_trade").
				WithEmoji(discord.ComponentEmoji{Name: "❎"}),
		)

		components = notifications.MarshalComponents([]discord.LayoutComponent{row})
	}

	return msg, components
}

func (h *TradeApiHandler) CreateTrade(ctx context.Context, in *CreateTradeInput) (*api.Output[any], error) {
	deps := h.deps
	session := session.GetSessionFromContext(ctx)
	initiator := session.Player

	recipient, err := deps.DB.Players.Find(ctx, in.PlayerID)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, HandleErrorJson(err, "Player not found")
		}
		return nil, HandleErrorJson(err, "Failed to fetch player")
	}

	initiatorTrades, err := deps.DB.Trades.
		Where(ant.Eq(&models.Trades.InitiatorID, initiator.ID)).
		All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch initiator's trades")
	}

	if len(initiatorTrades) >= maxOpenTrades {
		return nil, HandleErrorJson(nil, fmt.Sprintf("You have reached the maximum number of trades (%d)", maxOpenTrades))
	}

	for _, trade := range initiatorTrades {
		if trade.ReceiverID == recipient.ID {
			return nil, HandleErrorJson(nil, "You already have a trade with this player")
		}
	}

	req := in.Body

	initatorCardsUuids, err := stringListToUUIDList(req.Offer)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid card UUID format in offer")
	}
	receiveCardsUuids, err := stringListToUUIDList(req.Receive)
	if err != nil {
		return nil, HandleErrorJson(err, "Invalid card UUID format in receive")
	}

	// Check initator's cards
	initatorCards, err := deps.DB.PlayerCards(initiator.ID).
		Where(ant.In(&models.Cards.ID, initatorCardsUuids...)).
		IncludeOne(&models.Cards.Type).
		All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch initiator's cards")
	}

	if len(initatorCards) != len(initatorCardsUuids) {
		return nil, HandleErrorJson(nil, "Some cards in the offer do not belong to you")
	}

	// Check recipient's cards
	recipientCards, err := deps.DB.PlayerCards(recipient.ID).
		Where(ant.In(&models.Cards.ID, receiveCardsUuids...)).
		IncludeOne(&models.Cards.Type).
		All(ctx)
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to fetch recipient's cards")
	}

	if len(recipientCards) != len(receiveCardsUuids) {
		return nil, HandleErrorJson(nil, "Some cards in the receive do not belong to the recipient")
	}

	err = h.deps.DB.Trades.Insert(ctx, &models.Trade{
		InitiatorID:  initiator.ID,
		ReceiverID:   recipient.ID,
		OfferCards:   req.Offer,
		ReceiveCards: req.Receive,
	})
	if err != nil {
		return nil, HandleErrorJson(err, "Failed to create trade")
	}

	msg, components := discordTradeMessage(initatorCards, recipientCards, false)
	recipientMsg, recipientComponents := discordTradeMessage(recipientCards, initatorCards, true)

	// Send Discord messages to both players
	notifications.DispatchDm(h.deps, initiator, notifications.DmCategoryTrades, msg, components...)
	notifications.DispatchDm(h.deps, recipient, notifications.DmCategoryTrades, recipientMsg, recipientComponents...)

	return api.OkRedirect("/landing/discord/"), nil
}
