package admin

import (
	"cmp"
	"slices"

	"github.com/yyewolf/rwbyadv3/internal/badges"
	"github.com/yyewolf/rwbyadv3/internal/buffs"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

// Choice is one entry of a list the panel offers.
type Choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CardChoice is one card of the library. Grimm name their rarities their own
// way.
type CardChoice struct {
	Choice
	Grimm bool `json:"grimm"`
}

// Options is everything an action can name, and its limits: the cards, the
// sets a special box can be tied to, the badges an admin handles and the
// teams of the veteran pack.
type Options struct {
	Cards     []CardChoice `json:"cards"`
	Sets      []string     `json:"sets"`
	Badges    []Choice     `json:"badges"`
	PackSets  []string     `json:"packSets"`
	MaxAmount int64        `json:"maxAmount"`
	MaxBoxes  int64        `json:"maxBoxes"`
	MaxLevel  int64        `json:"maxLevel"`
	MaxEV     float64      `json:"maxEv"`
	MaxBuffs  int          `json:"maxBuffs"`

	MaxBackpack    int64 `json:"maxBackpack"`
	MaxBoostHours  int64 `json:"maxBoostHours"`
	MaxSuspendDays int   `json:"maxSuspendDays"`
	MaxGiftAmount  int64 `json:"maxGiftAmount"`
	MaxGiftBoxes   int64 `json:"maxGiftBoxes"`
	MaxNote        int   `json:"maxNote"`
}

// GrantOptions lists what can be given, sorted by name. Only sets a set box
// may roll from are listed, and only granted badges.
func GrantOptions() Options {
	o := Options{
		Cards:     make([]CardChoice, 0, len(cards.Cards)),
		Sets:      []string{},
		Badges:    []Choice{},
		MaxAmount: MaxAmount,
		MaxBoxes:  MaxBoxes,
		PackSets:  veterans.MainSets,
		MaxLevel:  models.MaxCardLevel,
		MaxEV:     MaxEV,
		MaxBuffs:  buffs.MaxBuffs,

		MaxBackpack:    MaxBackpack,
		MaxBoostHours:  MaxBoostHours,
		MaxSuspendDays: MaxSuspendDays,
		MaxGiftAmount:  MaxGiftAmount,
		MaxGiftBoxes:   MaxGiftBoxes,
		MaxNote:        maxNote,
	}

	for id, card := range cards.Cards {
		o.Cards = append(o.Cards, CardChoice{Choice{ID: id, Name: card.Name}, card.Type == cards.CardTypeGrimm})
	}
	slices.SortFunc(o.Cards, func(a, b CardChoice) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})

	for name, families := range lootbox.Sets(cards.Cards) {
		if families >= 2 {
			o.Sets = append(o.Sets, name)
		}
	}
	slices.Sort(o.Sets)

	for _, badge := range badges.All() {
		if badge.Kind == badges.KindGranted {
			o.Badges = append(o.Badges, Choice{ID: badge.ID, Name: badge.Emoji + " " + badge.Name})
		}
	}
	return o
}
