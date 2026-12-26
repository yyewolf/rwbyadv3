package lootbox

import (
	"math"
	"time"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Roll turns a picked card into a level-1 inventory card with the
// tier's IV and rarity dists. The tier's floor clamps the rarity up and
// never re-rolls it, so the Legendary and Collector shares stay the
// dist's own, and a floor of 0 leaves every rarity alone.
func Roll(r lootkit.Source, t Tier, card *cards.Card) *models.Card {
	c := models.Card{
		Level:           1,
		Available:       true,
		OwnedAt:         time.Now(),
		Metadata:        models.CardMetadata{Location: "inventory"},
		CardType:        card.ID,
		IndividualValue: t.IVDie.Float(r),
		Rarity:          int(math.Ceil(t.RarityDie.Float(r)/(100.0/6.0)) - 1),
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
func OpenBox(r lootkit.Source, box *models.LootBox, cs map[string]*cards.Card, now time.Time) *models.Card {
	tier := TierOf(box.Type)

	if box.CardTypeID != nil {
		if card, ok := cs[*box.CardTypeID]; ok {
			return Roll(r, tier, card)
		}
	}

	setID := ""
	if box.SetID != nil {
		setID = *box.SetID
	}

	picked := Pick(r, cs, setID, now)
	if picked == nil {
		return nil
	}
	return Roll(r, tier, picked)
}
