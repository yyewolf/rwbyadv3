package lootbox

import (
	"context"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// GrantLimited gives a player one limited box. Limited boxes are only granted
// by admins and events, so this is for a future /admin command to call; no
// command grants them yet. An empty cardTypeID grants a limited box for any
// card.
func GrantLimited(ctx context.Context, tx *models.DB, playerID string, cardTypeID string) error {
	box := &models.LootBox{
		PlayerID: playerID,
		Type:     models.LootBoxLimited,
	}
	if cardTypeID != "" {
		box.CardTypeID = &cardTypeID
	}

	return tx.LootBoxes.Insert(ctx, box)
}
