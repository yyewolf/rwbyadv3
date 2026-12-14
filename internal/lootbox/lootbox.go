package lootbox

import (
	"math"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// Roll turns a picked card into a level-1 inventory card with the
// tier's IV and rarity dice. The tier's floor clamps the rarity up —
// never re-rolls it, so the Legendary and Collector shares stay the
// dice's own — and a floor of 0 leaves every rarity alone.
func Roll(t Tier, card *cards.Card) *models.Card {
	c := models.Card{
		Level:           1,
		Available:       true,
		OwnedAt:         time.Now(),
		Metadata:        models.CardMetadata{Location: "inventory"},
		CardType:        card.ID,
		IndividualValue: stats.Roll(t.IVDie),
		Rarity:          int(math.Ceil(stats.Roll(t.RarityDie)/(100.0/6.0)) - 1),
	}
	if c.Rarity < t.Floor {
		c.Rarity = t.Floor
	}

	c.ExperiencePointsThreshold = c.GetNextLevelXP()

	return &c
}

// OpenBox opens one granted box row with its tier: a box granted for a
// card yields exactly that card while it exists, and a vanished card
// falls back to the box's set, or to an any-card pick. A set box rolls
// only from its set, seasonal variants included.
func OpenBox(box *models.LootBox, cs map[string]*cards.Card, now time.Time) *models.Card {
	tier := TierOf(box.Type)

	if box.CardTypeID != nil {
		if card, ok := cs[*box.CardTypeID]; ok {
			return Roll(tier, card)
		}
	}

	setID := ""
	if box.SetID != nil {
		setID = *box.SetID
	}

	picked := Pick(cs, setID, now)
	if picked == nil {
		return nil
	}
	return Roll(tier, picked)
}
