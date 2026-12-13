package lootbox

import (
	"math"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/filters"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

type Lootbox struct {
	possibilities []*cards.Card

	filter filters.Filter

	ivDie     stats.Dice
	rarityDie stats.Dice
}

func NewLootbox(options ...LootboxOption) *Lootbox {
	l := &Lootbox{}

	for _, option := range options {
		option(l)
	}

	return l
}

func (l *Lootbox) PickCard(m map[string]*cards.Card) *models.Card {
	// Only used the first time around
	if len(l.possibilities) == 0 {
		cards := make([]*cards.Card, 0, len(m))
		for _, card := range m {
			cards = append(cards, card)
		}
		l.possibilities = l.filter(cards)
	}

	n := stats.RandN(0, len(l.possibilities))
	pickedCard := l.possibilities[n]

	return l.roll(pickedCard)
}

// PickFrom opens a granted box: one whose row carries a CardTypeID yields
// exactly that card, still rolling this box's IV and rarity dice. Without a
// card type, or when the card no longer exists, any card passes the filter.
func (l *Lootbox) PickFrom(box *models.LootBox, m map[string]*cards.Card) *models.Card {
	if box.CardTypeID != nil {
		if pickedCard, ok := m[*box.CardTypeID]; ok {
			return l.roll(pickedCard)
		}
	}

	return l.PickCard(m)
}

func (l *Lootbox) roll(pickedCard *cards.Card) *models.Card {
	// Convert to model
	c := models.Card{
		Level:           1,
		Available:       true,
		OwnedAt:         time.Now(),
		Metadata:        models.CardMetadata{Location: "inventory"},
		CardType:        string(pickedCard.ID),
		IndividualValue: stats.Roll(l.ivDie),
		Rarity:          int(math.Ceil(stats.Roll(l.rarityDie)/(100.0/6.0)) - 1),
	}

	c.ExperiencePointsThreshold = c.GetNextLevelXP()

	return &c
}
