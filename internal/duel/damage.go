package duel

// damageOpts selects how one hit flows through the damage pipeline.
type damageOpts struct {
	Source      string // "attack", "semblance", "burn", "bleed", "script"
	Attack      string // attack id, when the damage comes from an attack
	IgnoreArmor bool   // skip the armor step (burn, bleed, and script damage on request)
	PierceAura  bool   // damage goes straight to Health, Aura is untouched
}

// applyDamage is the single damage path. Every damage in a fight — attacks,
// statuses and script effects — flows through here, so guard and the script
// hooks all sit in one place. It runs the before_hit hooks (attacker first,
// then the defender, each free to change hit.amount), applies the armor step
// unless IgnoreArmor, then the guard reduction on attack, script and
// semblance damage, splits the rest between Aura and Health, and records a
// damage event. amount is expected post-power but pre-armor for attacks.
//
// Burn and bleed have no attacker: only the damaged fighter's before_hit (as
// the defender) and on_damaged run for them.
//
// After the damage lands, on_death fires once on a fighter that just reached
// 0 health — before the fight can end, so its effects still apply — then
// on_hit on the attacker and on_damaged on the defender. Damage requested by
// a hook goes back through applyDamage at depth+1; at depth >= HookDepth
// damage is applied without hooks.
//
// Events are appended to the fight's event stream; the returned slice is the
// same events, for callers that want them directly. Do not append them again.
func (f *Fight) applyDamage(src, dst Side, amount int, opts damageOpts, depth int) []Event {
	if amount <= 0 {
		return nil
	}

	// The clash winner's own action hits harder, before any hook sees it.
	if f.boost >= 0 && src == f.boostSide {
		switch opts.Source {
		case "attack", "semblance", "script":
			amount = amount * (100 + f.boost) / 100
		}
	}

	// before_hit hooks see the pre-armor amount. A script error aborts the
	// hit; the fight is already ending.
	var hit *hitValue
	if depth < f.rules.HookDepth {
		hit = newHit(src, opts, amount, f.Snapshot(src))
		if opts.Source != "burn" && opts.Source != "bleed" {
			f.callHook(src, "before_hit", hit, depth)
		}
		if f.scriptErr == nil {
			f.callHook(dst, "before_hit", hit, depth)
		}
		if f.scriptErr != nil {
			return nil
		}
		amount = hit.amount
	}
	if amount <= 0 {
		return nil
	}

	if !opts.IgnoreArmor {
		armor := f.stats(dst).Armor
		amount = amount * 100 / (100 + armor)
	}

	// Guard reduces incoming attack, script and semblance damage, after the
	// armor step.
	switch opts.Source {
	case "attack", "script", "semblance":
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

	// on_death fires once per fighter, while the fight can still be ended
	// by the knockout check afterwards.
	if st.health <= 0 && !st.onDeathFired {
		st.onDeathFired = true
		f.callHook(dst, "on_death", nil, depth)
	}

	if hit != nil {
		// on_hit and on_damaged see the damage actually dealt, after armor
		// and guard.
		hit.amount = amount
		hit.writable = false
		if opts.Source != "burn" && opts.Source != "bleed" && f.scriptErr == nil {
			f.callHook(src, "on_hit", hit, depth)
		}
		if f.scriptErr == nil {
			f.callHook(dst, "on_damaged", hit, depth)
		}
	}
	if f.scriptErr != nil {
		return nil
	}
	return []Event{ev}
}
