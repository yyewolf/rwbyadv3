package models

import (
	"fmt"
	"log/slog"
	"math"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// EV is the card's trained EV as a decimal: the stored centi-EV divided by
// 100.
func (c *Card) EV() float64 {
	return float64(c.EffortValue) / 100
}

// EffectiveIV is the card's fighting Value: the box roll plus the EV
// trained onto it. It may go above 100.
func (c *Card) EffectiveIV() float64 {
	return c.IndividualValue + c.EV()
}

// FormatEV renders centi-EV as a decimal with two places: 643 is "6.43".
func FormatEV(centi int) string {
	return fmt.Sprintf("%.2f", float64(centi)/100)
}

// evSuffix is the " · EV +n.nn" fragment shown after Value, empty at EV 0.
func (c *Card) evSuffix() string {
	if c.EffortValue > 0 {
		return " · EV +" + FormatEV(c.EffortValue)
	}
	return ""
}

func (c *Card) FullString() string {
	def := c.Primitive()
	return fmt.Sprintf("%s level %d (%d/%dXP) %s (%.2f%%%s)", c.RarityString(), c.Level, c.ExperiencePoints, c.ExperiencePointsThreshold, def.Name, c.IndividualValue, c.evSuffix())
}

func (c *Card) PartialString() string {
	def := c.Primitive()
	return fmt.Sprintf("%s lvl %d %s (%.2f%%%s)", c.RarityString(), c.Level, def.Name, c.IndividualValue, c.evSuffix())
}

// raritySymbols mark the rarities in text, common to collector.
var raritySymbols = [...]string{"□", "◇", "♡", "♤", "♧", "☆"}

// RarityString is the card's rarity with its symbol and a plus for each buff.
func (c *Card) RarityString() string {
	var name string
	if c.Rarity >= 0 && c.Rarity < len(raritySymbols) {
		name = raritySymbols[c.Rarity] + " " + cards.RarityName(c.Rarity)
	}
	return name + strings.Repeat("+", c.Buffs)
}

// IsGrimm reports whether the card's definition is a Grimm card. A
// definition the card library does not know, or one written before the type
// field existed, is a character.
func (c *Card) IsGrimm() bool {
	def := c.Primitive()
	return def != nil && def.Type == cards.CardTypeGrimm
}

func (c *Card) RarityToColor() int {
	EmbedColor := 0
	switch c.Rarity {
	case 0: // Common
		EmbedColor = 0x808080
	case 1: // Uncommon
		EmbedColor = 0x7CFC00
	case 2: // Rare
		EmbedColor = 0x87CEEB
	case 3: // Very Rare
		EmbedColor = 0xBA55D3
	case 4: // Legendary
		EmbedColor = 0xFFD700
	case 5: // Collector
		EmbedColor = 0xFF0000
	}
	return EmbedColor
}

func (c *Card) Message() (*discord.File, discord.Embed, discord.LayoutComponent) {
	// The art is a cutout: the portrait stands it in the card's tier light.
	img, err := cards.Portrait(c.CardType, c.Rarity)
	if err != nil {
		slog.Error("no image found, safeguard failed :o", "err", err)
		panic("no image found, safeguard failed :o")
	}

	f := discord.NewFile("ch.png", "", img)

	def := c.Primitive()
	stats := c.ComputedStats()

	inline := true

	embed := discord.NewEmbed().
		WithTitlef("Level %d %s (%d/%d XP)", c.Level, def.Name, c.ExperiencePoints, c.ExperiencePointsThreshold).
		WithColor(c.RarityToColor()).
		AddFields(
			discord.EmbedField{
				Name:   "**General :**",
				Inline: &inline,
				Value: fmt.Sprintf("Category : **%v**\n", strings.Join(def.Categories, ", ")) +
					fmt.Sprintf("Rarity : %s\n", c.RarityString()) +
					fmt.Sprintf("Value : %.2f%%%s\n", c.IndividualValue, c.evSuffix()),
			},
			discord.EmbedField{
				Name:   "**Stats :**",
				Inline: &inline,
				Value: fmt.Sprintf("Health : %d\n", stats.Health) +
					fmt.Sprintf("Aura : %d\n", stats.Aura) +
					fmt.Sprintf("Armor : %v\n", stats.Armor) +
					fmt.Sprintf("Damage : %v\n", stats.Damage),
			},
		).
		WithThumbnail("attachment://ch.png")

	// Cards made by someone carry their credits, as V2's "Special
	// thanks to" did.
	if lines := def.CreditLines(); len(lines) > 0 {
		embed = embed.AddField("**Credits :**", strings.Join(lines, "\n"), false)
	}

	return f, embed, nil
}

func (c *Card) Primitive() *cards.Card {
	return cards.Cards[c.CardType]
}

// ComputedStats derives the card's stats from its type, level, effective
// Value (IV + EV), rarity and buffs. Nothing is stored: a level-up changes
// them by itself.
func (c *Card) ComputedStats() cards.Stats {
	return cards.ComputeStats(c.Primitive(), c.Level, c.EffectiveIV(), c.Rarity, c.Buffs)
}

func (c *Card) GetNextLevelXP() int64 {
	return int64(50*c.Level*c.Level + 100)
}

// MaxCardLevel is the highest level a card reaches. A card there earns no
// more XP, and stats stop growing with level.
const MaxCardLevel = 500

// XPBoostPercent is what a bought XP boost multiplies an XP reward by, the
// same at every level.
const XPBoostPercent = 150

// GetXPReward rolls the card XP of one reward at the given multiplier. A
// boost scales the roll by XPBoostPercent.
func (c *Card) GetXPReward(r lootkit.Source, multiplier int, boost bool) int64 {
	if c.Level >= MaxCardLevel {
		return 0
	}
	rint := multiplier * int(c.Level)
	add := int64(float64((xpRoll(r, 26+rint))+15) * (math.Pow(float64(c.Level), 0.72) + 1))
	if boost {
		add = add * XPBoostPercent / 100
	}
	return add
}

// GiveXP adds XP and levels the card up as far as it goes, stopping at
// MaxCardLevel: whatever is left past the cap is dropped, so no reward,
// however large, can push a card beyond it.
func (c *Card) GiveXP(XP int64) (levelUp bool) {
	if c.Level >= MaxCardLevel {
		return false
	}
	for c.ExperiencePoints+XP > c.ExperiencePointsThreshold {
		levelUp = true
		XP -= c.ExperiencePointsThreshold - c.ExperiencePoints
		c.Level++
		c.ExperiencePoints = 0
		c.ExperiencePointsThreshold = c.GetNextLevelXP()
		if c.Level >= MaxCardLevel {
			return levelUp
		}
	}
	c.ExperiencePoints += XP
	c.ExperiencePointsThreshold = c.GetNextLevelXP()
	return levelUp
}
