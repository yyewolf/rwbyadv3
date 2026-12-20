package cards

import (
	"fmt"
	"strings"
	"time"
)

func validate(card *Card) error {
	if card.Scarcity < 0 || card.Scarcity > 5 {
		return fmt.Errorf("scarcity must be between 0 and 5, got %d", card.Scarcity)
	}

	if card.Released != "" {
		if _, err := time.Parse("2006-01-02", card.Released); err != nil {
			return fmt.Errorf("released must be YYYY-MM-DD, got %q", card.Released)
		}
	}

	for kind, value := range card.Credits {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("credits.%s must not be empty", kind)
		}
	}

	if len(card.Attacks) != AttacksPerCard {
		return fmt.Errorf("must have exactly %d attacks, got %d", AttacksPerCard, len(card.Attacks))
	}

	seen := make(map[string]bool, len(card.Attacks))
	for _, attack := range card.Attacks {
		if seen[attack.ID] {
			return fmt.Errorf("duplicate attack id %q", attack.ID)
		}
		seen[attack.ID] = true
	}

	if card.BaseStats.Aura <= 0 {
		return fmt.Errorf("base_stats.aura must be greater than 0")
	}
	if card.BaseStats.Health <= 0 {
		return fmt.Errorf("base_stats.health must be greater than 0")
	}

	for _, attack := range card.Attacks {
		for _, effect := range attack.Effects {
			if err := validateEffect(fmt.Sprintf("attack %q", attack.ID), effect); err != nil {
				return err
			}
		}
	}

	if card.Semblance != nil {
		for _, effect := range card.Semblance.Effects {
			if err := validateEffect("semblance", effect); err != nil {
				return err
			}
		}
	}

	for key, value := range card.State {
		switch value.(type) {
		case int, float64, bool, string:
		default:
			return fmt.Errorf("state %q: default value must be an int, float, bool or string, got %T", key, value)
		}
	}

	hasFreeAttack := false
	for _, attack := range card.Attacks {
		if attack.AuraCost == 0 && attack.Cooldown == 0 {
			hasFreeAttack = true
			break
		}
	}
	if !hasFreeAttack {
		return fmt.Errorf("needs at least one free attack (aura_cost == 0 and cooldown == 0)")
	}

	return nil
}

func isStatus(status string) bool {
	for _, s := range Statuses {
		if s == status {
			return true
		}
	}
	return false
}

// validateEffect checks one YAML effect (an attack's or the semblance's).
// owner names the field in the error, e.g. `attack "rend"`.
func validateEffect(owner string, effect Effect) error {
	if !isStatus(effect.Status) {
		return fmt.Errorf("%s: unknown status %q", owner, effect.Status)
	}

	switch effect.Status {
	case "buff", "debuff":
		switch effect.Stat {
		case "damage", "armor", "speed", "healing":
		default:
			return fmt.Errorf("%s: status %q requires a stat among damage, armor, speed, healing, got %q", owner, effect.Status, effect.Stat)
		}
	default:
		if effect.Stat != "" {
			return fmt.Errorf("%s: status %q must not set a stat, got %q", owner, effect.Status, effect.Stat)
		}
	}

	if effect.Target != "self" && effect.Target != "foe" {
		return fmt.Errorf("%s: effect target must be self or foe, got %q", owner, effect.Target)
	}
	return nil
}
