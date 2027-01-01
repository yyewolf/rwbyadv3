package admin

import (
	"context"
	"fmt"
	"math"
	"time"
	"uuid"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/buffs"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/trades"
	"github.com/yyewolf/rwbyadv3/internal/upgrade"
)

const (
	maxRarity = 5
	// MaxEV is the highest EV a card carries, in points.
	MaxEV = float64(upgrade.EVCap) / 100
)

// CardStats are the stored values a card's stats are computed from. EV is in
// points, as players read it.
type CardStats struct {
	Level  int64
	Rarity int
	IV     float64
	EV     float64
	Buffs  int
}

func (c CardStats) check() error {
	switch {
	case c.Level < 1 || c.Level > models.MaxCardLevel:
		return Refused(fmt.Sprintf("The level must be between 1 and %d.", models.MaxCardLevel))
	case c.Rarity < 0 || c.Rarity > maxRarity:
		return Refused("Unknown rarity.")
	case !(c.IV >= 0 && c.IV <= 100):
		return Refused("The IV must be between 0 and 100.")
	case !(c.EV >= 0 && c.EV <= MaxEV):
		return Refused(fmt.Sprintf("The EV must be between 0 and %g.", MaxEV))
	case c.Buffs < 0 || c.Buffs > buffs.MaxBuffs:
		return Refused(fmt.Sprintf("The buffs must be between 0 and %d.", buffs.MaxBuffs))
	}
	return nil
}

func (c CardStats) centiEV() int { return int(math.Round(c.EV * 100)) }

// PreviewStats is what a card with these values fights with.
func PreviewStats(cardType string, c CardStats) (cards.Stats, error) {
	def, ok := cards.Cards[cardType]
	if !ok {
		return cards.Stats{}, Refused("Unknown card.")
	}
	if err := c.check(); err != nil {
		return cards.Stats{}, err
	}
	return cards.ComputeStats(def, c.Level, c.IV+c.EV, c.Rarity, c.Buffs), nil
}

// cardName is a card's name, or its id when the library lost it.
func cardName(cardType string) string {
	if def := cards.Cards[cardType]; def != nil {
		return def.Name
	}
	return cardType
}

// PlayerCards lists every card a player owns, in inventory order.
func (s *Service) PlayerCards(ctx context.Context, playerID string) ([]*models.Card, error) {
	return s.deps.DB.PlayerCards(playerID).All(ctx)
}

// GiveCard puts a card with exactly these values in a player's backpack,
// even a full one: they must make room before opening more boxes.
func (s *Service) GiveCard(ctx context.Context, a Action, cardType string, c CardStats) (string, error) {
	if _, ok := cards.Cards[cardType]; !ok {
		return "", Refused("Unknown card.")
	}
	if err := c.check(); err != nil {
		return "", err
	}

	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		count, err := tx.PlayerCards(player.ID).Count(ctx)
		if err != nil {
			return err
		}
		card := &models.Card{
			PlayerID:        player.ID,
			CardType:        cardType,
			Position:        float64(count),
			Available:       true,
			Level:           c.Level,
			Rarity:          c.Rarity,
			Buffs:           c.Buffs,
			IndividualValue: c.IV,
			EffortValue:     c.centiEV(),
			Metadata:        models.CardMetadata{Location: "inventory"},
			OwnedAt:         time.Now(),
		}
		card.ExperiencePointsThreshold = card.GetNextLevelXP()
		if err := tx.Cards.Insert(ctx, card); err != nil {
			return err
		}
		// A first card is the selected one, as when it comes from a box.
		if player.SelectedCardID == nil {
			if err := tx.UpdatePlayer(ctx, player.ID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
				return err
			}
		}

		// card.created keeps the card counts right. Its source keeps the
		// card off the public pulls.
		if err := ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindCardCreated,
			Source:   ledger.SourceAdmin,
			PlayerID: player.ID,
			CardID:   &card.ID,
			Data:     map[string]any{"type": cardType, "rarity": c.Rarity, "iv": c.IV},
		}); err != nil {
			return err
		}
		if err := a.record(ctx, tx, ledger.KindAdminOther, map[string]any{
			"what": "give_card", "type": cardType, "rarity": c.Rarity, "level": c.Level,
			"iv": c.IV, "ev": c.EV, "buffs": c.Buffs,
		}, ledger.WithCard(card.ID)); err != nil {
			return err
		}
		badges.Collect(ctx, tx, ledger.SourceAdmin, player.ID, cards.Cards, time.Now())
		return nil
	})
	if err != nil {
		return "", err
	}

	a.log("give_card", "type", cardType, "stats", c)
	return fmt.Sprintf("Gave %s to %s.", cardName(cardType), player.Username) +
		s.tell(a, player, fmt.Sprintf("%s (level %d)", cardName(cardType), c.Level), ""), nil
}

// idleCard locks a card of the player that nothing is using. Another player
// may be about to pay for a listed or offered card as they saw it, and a
// fight or a forge session writes the card back when it ends.
func idleCard(ctx context.Context, tx *models.DB, playerID string, cardID uuid.UUID) (*models.Card, error) {
	card, err := tx.Cards.Where(ant.Eq(&models.Cards.ID, cardID)).ForUpdate().Single(ctx)
	if models.IsNotFound(err) || (err == nil && card.PlayerID != playerID) {
		return nil, Refused("This player no longer has this card.")
	}
	if err != nil {
		return nil, err
	}

	if !card.Available {
		return nil, Refused("This card is listed, in an auction or on a mission.")
	}
	offered, err := trades.CardInOpenTrade(ctx, tx, playerID, cardID, time.Now())
	if err != nil {
		return nil, err
	}
	if offered {
		return nil, Refused("This card is part of an open trade.")
	}

	for _, use := range []struct {
		in    string
		check func(context.Context) (bool, error)
	}{
		{"a forge session", tx.CardUpgradeSessions.Where(
			ant.Eq(&models.CardUpgradeSessions.CardID, cardID),
			ant.Eq(&models.CardUpgradeSessions.Status, models.UpgradeOpen),
		).Exists},
		{"a dungeon run", tx.Dungeons.Where(
			ant.Eq(&models.Dungeons.CardID, cardID),
			ant.Eq(&models.Dungeons.Status, models.DungeonActive),
		).Exists},
		{"a fight", tx.PveFights.Where(
			ant.Eq(&models.PveFights.CardID, cardID),
			ant.Eq(&models.PveFights.Status, models.PveActive),
		).Exists},
		{"a duel", tx.Duels.Where(
			ant.In(&models.Duels.Status, models.DuelPending, models.DuelActive),
			ant.Or(
				ant.Eq(&models.Duels.ChallengerCardID, &cardID),
				ant.Eq(&models.Duels.OpponentCardID, &cardID),
			),
		).Exists},
	} {
		busy, err := use.check(ctx)
		if err != nil {
			return nil, err
		}
		if busy {
			return nil, Refused("This card is in " + use.in + ". Try again once it is over.")
		}
	}
	return card, nil
}

// CardEdit is what to change on a card; nil keeps the value.
type CardEdit struct {
	Level  *int64
	XP     *int64
	Rarity *int
	IV     *float64
	EV     *float64
	Buffs  *int
}

// EditCard changes a card's stored values, from which its stats follow. A new
// level starts at 0 XP unless the edit says otherwise.
func (s *Service) EditCard(ctx context.Context, a Action, cardID uuid.UUID, edit CardEdit) (string, error) {
	var name string
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		card, err := idleCard(ctx, tx, player.ID, cardID)
		if err != nil {
			return err
		}
		name = cardName(card.CardType)

		// Only what changes is checked and recorded.
		before, after := map[string]any{}, map[string]any{}
		want := CardStats{Level: 1}
		if edit.Level != nil && *edit.Level != card.Level {
			before["level"], after["level"] = card.Level, *edit.Level
			want.Level = *edit.Level
		}
		if edit.Rarity != nil && *edit.Rarity != card.Rarity {
			before["rarity"], after["rarity"] = card.Rarity, *edit.Rarity
			want.Rarity = *edit.Rarity
		}
		if edit.IV != nil && *edit.IV != card.IndividualValue {
			before["iv"], after["iv"] = card.IndividualValue, *edit.IV
			want.IV = *edit.IV
		}
		if edit.EV != nil && *edit.EV != card.EV() {
			before["ev"], after["ev"] = card.EV(), *edit.EV
			want.EV = *edit.EV
		}
		if edit.Buffs != nil && *edit.Buffs != card.Buffs {
			before["buffs"], after["buffs"] = card.Buffs, *edit.Buffs
			want.Buffs = *edit.Buffs
		}
		if err := want.check(); err != nil {
			return err
		}

		if _, ok := after["level"]; ok {
			card.Level = want.Level
			before["xp"], after["xp"] = card.ExperiencePoints, int64(0)
			card.ExperiencePoints = 0
			card.ExperiencePointsThreshold = card.GetNextLevelXP()
		}
		if _, ok := after["rarity"]; ok {
			card.Rarity = want.Rarity
		}
		if _, ok := after["iv"]; ok {
			card.IndividualValue = want.IV
		}
		if _, ok := after["ev"]; ok {
			card.EffortValue = want.centiEV()
		}
		if _, ok := after["buffs"]; ok {
			card.Buffs = want.Buffs
		}
		if edit.XP != nil && *edit.XP != card.ExperiencePoints {
			most := card.ExperiencePointsThreshold
			if card.Level >= models.MaxCardLevel {
				most = 0
			}
			if *edit.XP < 0 || *edit.XP > most {
				return Refused(fmt.Sprintf("At level %d the XP must be between 0 and %d.", card.Level, most))
			}
			if _, ok := before["xp"]; !ok {
				before["xp"] = card.ExperiencePoints
			}
			after["xp"] = *edit.XP
			card.ExperiencePoints = *edit.XP
		}
		if len(after) == 0 {
			return Refused("Nothing changed.")
		}

		if _, err := tx.Cards.UpdateMany(ctx, []*models.Card{card},
			ant.F(&models.Cards.Level),
			ant.F(&models.Cards.ExperiencePoints),
			ant.F(&models.Cards.ExperiencePointsThreshold),
			ant.F(&models.Cards.Rarity),
			ant.F(&models.Cards.IndividualValue),
			ant.F(&models.Cards.EffortValue),
			ant.F(&models.Cards.Buffs),
		); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{
			"what": "edit_card", "type": card.CardType, "before": before, "after": after,
		}, ledger.WithCard(card.ID))
	})
	if err != nil {
		return "", err
	}

	a.log("edit_card", "card", cardID)
	return fmt.Sprintf("Changed %s's %s.", player.Username, name), nil
}

// RemoveCard deletes a card and pays nothing for it. The ledger keeps what it
// was, so it can be given again.
func (s *Service) RemoveCard(ctx context.Context, a Action, cardID uuid.UUID) (string, error) {
	var name string
	player, err := s.act(ctx, &a, func(tx *models.DB, player *models.Player) error {
		card, err := idleCard(ctx, tx, player.ID, cardID)
		if err != nil {
			return err
		}
		name = cardName(card.CardType)
		if _, err := tx.Cards.Where(ant.Eq(&models.Cards.ID, cardID)).Delete(ctx); err != nil {
			return err
		}
		if err := ledger.Record(ctx, tx, ledger.Event{
			Kind:     ledger.KindCardReleased,
			Source:   ledger.SourceAdmin,
			PlayerID: player.ID,
			CardID:   &cardID,
			Data:     map[string]any{"type": card.CardType, "rarity": card.Rarity, "payout": 0},
		}); err != nil {
			return err
		}
		return a.record(ctx, tx, ledger.KindAdminOther, map[string]any{
			"what": "remove_card", "type": card.CardType, "rarity": card.Rarity, "level": card.Level,
			"xp": card.ExperiencePoints, "iv": card.IndividualValue, "ev": card.EV(), "buffs": card.Buffs,
		}, ledger.WithCard(cardID))
	})
	if err != nil {
		return "", err
	}

	a.log("remove_card", "card", cardID)
	return fmt.Sprintf("Removed %s from %s.", name, player.Username), nil
}
