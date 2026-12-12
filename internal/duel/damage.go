package duel

// damageOpts selects how one hit flows through the damage pipeline.
type damageOpts struct {
	Source      string // "attack", "semblance", "burn", "bleed", "script"
	Attack      string // attack id, when the damage comes from an attack
	IgnoreArmor bool   // skip the armor step (burn, bleed, and script damage on request)
	PierceAura  bool   // damage goes straight to Health, Aura is untouched
}

// applyDamage is the single damage path. Every damage in a fight — attacks,
// statuses and script effects — flows through here, so guard and later tasks
// (on_damaged hooks) hook in at one place. It applies the armor step unless
// IgnoreArmor, then the guard reduction on attack and script damage, splits
// the rest between Aura and Health, and records a damage event. amount is
// expected post-power but pre-armor for attacks.
//
// Events are appended to the fight's event stream; the returned slice is the
// same events, for callers that want them directly. Do not append them again.
// depth counts nested damage from hooks; Task 5 fires on_damaged/on_hit while
// depth < rules.HookDepth.
func (f *Fight) applyDamage(src, dst Side, amount int, opts damageOpts, depth int) []Event {
	if amount <= 0 {
		return nil
	}

	if !opts.IgnoreArmor {
		armor := f.stats(dst).Armor
		amount = amount * 100 / (100 + armor)
	}

	// Guard reduces incoming attack and script damage, after the armor step.
	switch opts.Source {
	case "attack", "script":
		if g := min(f.guardStrength(dst), 100); g > 0 {
			amount = amount * (100 - g) / 100
		}
	}

	st := &f.fighters[dst]
	auraDamage := 0
	healthDamage := amount
	if !opts.PierceAura {
		auraDamage = min(st.aura, amount)
		healthDamage = amount - auraDamage
		st.aura -= auraDamage
	}
	st.health = max(0, st.health-healthDamage)

	ev := Event{
		Kind:         EventDamage,
		Actor:        src,
		Target:       dst,
		Attack:       opts.Attack,
		Source:       opts.Source,
		Amount:       amount,
		AuraDamage:   auraDamage,
		HealthDamage: healthDamage,
	}
	f.emit(ev)
	return []Event{ev}
}
