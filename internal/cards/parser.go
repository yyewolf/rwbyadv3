package cards

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const AttacksPerCard = 4

var Statuses = []string{"burn", "bleed", "guard", "buff", "debuff", "stun"}

type BaseStats struct {
	Health  int `yaml:"health"`
	Aura    int `yaml:"aura"`
	Armor   int `yaml:"armor"`
	Damage  int `yaml:"damage"`
	Healing int `yaml:"healing"`
	Speed   int `yaml:"speed"`
}

type Effect struct {
	Status   string
	Target   string // "self"|"foe"
	Strength int
	Turns    int
	Stat     string // buff/debuff only: damage|armor|speed|healing
}

// ClashNone is the clash type of an attack that takes no part in the
// rock-paper-scissors: it neither beats nor loses to anything.
const ClashNone = "none"

type Attack struct {
	ID       string
	Name     string
	Power    int
	Speed    int
	Stun     int
	Heal     int // percentage of the healing stat
	AuraCost int `yaml:"aura_cost"`
	AuraGain int `yaml:"aura_gain"`
	Cooldown int
	Effects  []Effect
	Script   string    // name of a function in the card's script
	Kind     SkillKind `yaml:"kind"`  // melee, ranged or dash; how it behaves in the arena
	Clash    string    `yaml:"clash"` // clash type in duels; empty derives it from the attack
}

type Semblance struct {
	Name     string
	Desc     string
	AuraCost int `yaml:"aura_cost"`
	Speed    int

	// YAML-only resolution: without a semblance script the semblance
	// resolves like an attack carrying these fields. They must be absent
	// when the card's script defines semblance(ctx).
	Power   int
	Heal    int // percentage of the healing stat
	Stun    int
	Effects []Effect
}

// Look is a card's optional arena appearance: one of the shared pixel bodies
// and the four hex colours (hair, outfit, accent, skin) the client recolours.
// Variants inherit their parent's look unless they set one.
type Look struct {
	Body    string   `yaml:"body"`
	Palette []string `yaml:"palette"`
}

type Card struct {
	ID         string   `yaml:"id"`
	Name       string   `yaml:"name"`
	Type       CardType `yaml:"type"`
	Team       string   `yaml:"team"`
	Categories []string `yaml:"categories"`

	// Scarcity is 1..5, 0 means unset. Released is the card's release
	// date as YYYY-MM-DD, empty when unset. Variants inherit both from
	// their parent unless they set their own.
	Scarcity int    `yaml:"scarcity"`
	Released string `yaml:"released"`

	// Lootable marks whether the card may come out of a loot box pick;
	// unset means lootable. Variants inherit the parent's setting unless
	// they set their own. An unlootable card stays fully defined: owned
	// copies keep rendering, and a card box granted for it still yields
	// it — only the random picks skip it.
	Lootable *bool `yaml:"lootable"`

	// Credits names who made the card, keyed by credit kind: "author"
	// for an OC's creator, "image_author" for who drew the art. A value
	// may name several people on separate lines. Variants inherit the
	// parent's credits unless they set their own.
	Credits map[string]string `yaml:"credits"`

	BaseStats BaseStats  `yaml:"base_stats"`
	Attacks   []Attack   `yaml:"attacks"`
	Semblance *Semblance `yaml:"semblance"`
	Look      *Look      `yaml:"look"`

	Script       string         `yaml:"script"`   // path relative to the card file, as written in YAML
	ScriptSource string         `yaml:"-"`        // file contents, read at load
	State        map[string]any `yaml:"state"`    // declared state with default values
	Parent       *Card          `yaml:"-"`        // for variants
	Variants     []*Card        `yaml:"variants"` // unused after parsing
}

func (a *Card) doVariants() []*Card {
	var b []*Card

	// Firstly, the card itself is the first variant
	b = append(b, a)

	for _, variant := range a.Variants {
		// Then all variant inherit the card's properties
		c := *a

		// Scalars and slices are replaced as a whole when the variant sets them
		if variant.ID != "" {
			c.ID = variant.ID
		}
		if variant.Name != "" {
			c.Name = variant.Name
		}
		if variant.Type != "" {
			c.Type = variant.Type
		}
		if variant.Team != "" {
			c.Team = variant.Team
		}
		if variant.Scarcity != 0 {
			c.Scarcity = variant.Scarcity
		}
		if variant.Released != "" {
			c.Released = variant.Released
		}
		if variant.Lootable != nil {
			c.Lootable = variant.Lootable
		}
		if variant.Credits != nil {
			c.Credits = variant.Credits
		}
		if len(variant.Categories) > 0 {
			c.Categories = variant.Categories
		}

		// The rest is a deep merge
		c.BaseStats = mergeBaseStats(a.BaseStats, variant.BaseStats)
		c.Attacks = mergeAttacks(a.Attacks, variant.Attacks)
		c.Semblance = mergeSemblance(a.Semblance, variant.Semblance)
		if variant.Look != nil {
			c.Look = variant.Look
		}
		if variant.Script != "" {
			c.Script = variant.Script
			c.ScriptSource = ""
		}
		if variant.State != nil {
			c.State = variant.State
		}

		c.Parent = a

		b = append(b, &c)
	}

	for _, card := range b {
		card.Variants = b
	}

	return b
}

func mergeBaseStats(parent, variant BaseStats) BaseStats {
	merged := parent

	if variant.Health != 0 {
		merged.Health = variant.Health
	}
	if variant.Aura != 0 {
		merged.Aura = variant.Aura
	}
	if variant.Armor != 0 {
		merged.Armor = variant.Armor
	}
	if variant.Damage != 0 {
		merged.Damage = variant.Damage
	}
	if variant.Healing != 0 {
		merged.Healing = variant.Healing
	}
	if variant.Speed != 0 {
		merged.Speed = variant.Speed
	}

	return merged
}

func mergeAttacks(parent, variant []Attack) []Attack {
	if len(variant) == 0 {
		return parent
	}

	merged := make([]Attack, 0, len(parent)+len(variant))

	byID := make(map[string]Attack, len(variant))
	for _, v := range variant {
		byID[v.ID] = v
	}

	// Order follows the parent: matched attacks are merged in place
	parentIDs := make(map[string]bool, len(parent))
	for _, p := range parent {
		parentIDs[p.ID] = true

		if v, ok := byID[p.ID]; ok {
			merged = append(merged, mergeAttack(p, v))
			continue
		}

		merged = append(merged, p)
	}

	// Attacks that don't match a parent attack are appended
	for _, v := range variant {
		if !parentIDs[v.ID] {
			merged = append(merged, v)
		}
	}

	return merged
}

func mergeAttack(parent, variant Attack) Attack {
	merged := parent

	if variant.Name != "" {
		merged.Name = variant.Name
	}
	if variant.Power != 0 {
		merged.Power = variant.Power
	}
	if variant.Speed != 0 {
		merged.Speed = variant.Speed
	}
	if variant.Stun != 0 {
		merged.Stun = variant.Stun
	}
	if variant.Heal != 0 {
		merged.Heal = variant.Heal
	}
	if variant.AuraCost != 0 {
		merged.AuraCost = variant.AuraCost
	}
	if variant.AuraGain != 0 {
		merged.AuraGain = variant.AuraGain
	}
	if variant.Cooldown != 0 {
		merged.Cooldown = variant.Cooldown
	}
	if len(variant.Effects) > 0 {
		merged.Effects = variant.Effects
	}
	if variant.Script != "" {
		merged.Script = variant.Script
	}
	if variant.Kind != "" {
		merged.Kind = variant.Kind
	}
	if variant.Clash != "" {
		merged.Clash = variant.Clash
	}

	return merged
}

func mergeSemblance(parent, variant *Semblance) *Semblance {
	if variant == nil {
		return parent
	}
	if parent == nil {
		return variant
	}

	merged := *parent

	if variant.Name != "" {
		merged.Name = variant.Name
	}
	if variant.Desc != "" {
		merged.Desc = variant.Desc
	}
	if variant.AuraCost != 0 {
		merged.AuraCost = variant.AuraCost
	}
	if variant.Speed != 0 {
		merged.Speed = variant.Speed
	}
	if variant.Power != 0 {
		merged.Power = variant.Power
	}
	if variant.Heal != 0 {
		merged.Heal = variant.Heal
	}
	if variant.Stun != 0 {
		merged.Stun = variant.Stun
	}
	if len(variant.Effects) > 0 {
		merged.Effects = variant.Effects
	}

	return &merged
}

func loadCardFile(location string) ([]*Card, error) {
	data, err := os.ReadFile(location)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", location, err)
	}

	var card Card
	if err := yaml.Unmarshal(data, &card); err != nil {
		return nil, fmt.Errorf("parse %s: %w", location, err)
	}

	family := card.doVariants()

	dir := filepath.Dir(location)
	for _, c := range family {
		if c.Script != "" {
			scriptData, err := os.ReadFile(filepath.Join(dir, c.Script))
			if err != nil {
				return nil, fmt.Errorf("card %s: script %s: %w", c.ID, c.Script, err)
			}
			c.ScriptSource = string(scriptData)
		}

		if err := validate(c); err != nil {
			return nil, fmt.Errorf("card %s: %w", c.ID, err)
		}
	}

	return family, nil
}

func LoadCards(location string) (map[string]*Card, error) {
	// Location points to a folder that only contains .yml files
	folder, err := os.Open(location)
	if err != nil {
		return nil, fmt.Errorf("cards: %w", err)
	}

	files, err := folder.ReadDir(-1)
	if err != nil {
		return nil, fmt.Errorf("cards: read %s: %w", location, err)
	}

	cardMap := make(map[string]*Card)

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		ext := filepath.Ext(file.Name())
		if ext != ".yml" && ext != ".yaml" {
			continue
		}

		family, err := loadCardFile(filepath.Join(location, file.Name()))
		if err != nil {
			return nil, fmt.Errorf("cards: %w", err)
		}

		for _, card := range family {
			if _, ok := cardMap[card.ID]; ok {
				return nil, fmt.Errorf("cards: duplicate card ID %q", card.ID)
			}

			cardMap[card.ID] = card
		}
	}

	return cardMap, nil
}

var Cards map[string]*Card

func ParseCards(location string) {
	cards, err := LoadCards(location)
	if err != nil {
		slog.Error("Failed to load cards", "err", err)
		os.Exit(1)
	}

	Cards = cards
}
