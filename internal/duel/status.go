package duel

// activeStatus is one status on a fighter. Buff and debuff carry the stat
// they modify; every other status leaves it empty.
type activeStatus struct {
	Name     string
	Stat     string
	Strength int
	Turns    int
}

// applyStatus applies one status without a stat (burn, bleed, guard, stun).
// Task 5's ctx.apply calls it.
func (f *Fight) applyStatus(target Side, status string, strength, turns int) []Event {
	return f.applyStatusFull(target, status, "", strength, turns)
}

// applyStatusFull applies one status, with the stat buff and debuff modify.
// Reapplying a status the fighter already has keeps the longer duration and
// the stronger strength; buff and debuff are separate statuses per stat.
// Stun is not stored: it works exactly like an attack stun and its duration
// is ignored.
func (f *Fight) applyStatusFull(target Side, status, stat string, strength, turns int) []Event {
	if status == "stun" {
		if !f.canStun(target) {
			return nil
		}
		f.fighters[target].stunned = true
		ev := Event{Kind: EventStatus, Actor: target, Target: target, Status: status}
		f.emit(ev)
		return []Event{ev}
	}

	st := &f.fighters[target]
	for i := range st.statuses {
		if st.statuses[i].Name != status || st.statuses[i].Stat != stat {
			continue
		}
		st.statuses[i].Strength = max(st.statuses[i].Strength, strength)
		st.statuses[i].Turns = max(st.statuses[i].Turns, turns)
		ev := Event{Kind: EventStatus, Actor: target, Target: target, Status: status, Amount: st.statuses[i].Strength}
		f.emit(ev)
		return []Event{ev}
	}

	st.statuses = append(st.statuses, activeStatus{Name: status, Stat: stat, Strength: strength, Turns: turns})
	ev := Event{Kind: EventStatus, Actor: target, Target: target, Status: status, Amount: strength}
	f.emit(ev)
	return []Event{ev}
}

// cleanse removes every instance of one status from a fighter, reporting each
// removal with an expire event. Cleansing a status the fighter does not have
// produces no events.
func (f *Fight) cleanse(target Side, status string) []Event {
	st := &f.fighters[target]
	kept := make([]activeStatus, 0, len(st.statuses))
	var removed []activeStatus
	for _, s := range st.statuses {
		if s.Name == status {
			removed = append(removed, s)
			continue
		}
		kept = append(kept, s)
	}
	if len(removed) == 0 {
		return nil
	}
	st.statuses = kept

	events := make([]Event, 0, len(removed))
	for _, s := range removed {
		ev := Event{Kind: EventExpire, Actor: target, Target: target, Status: s.Name, Source: "cleanse"}
		f.emit(ev)
		events = append(events, ev)
	}
	return events
}

// tickBurn applies every burn status on one fighter at turn start: strength
// damage that ignores armor, split between Aura and Health like any damage.
func (f *Fight) tickBurn(s Side) {
	for _, status := range f.fighters[s].statuses {
		if status.Name == "burn" {
			f.applyDamage(s, s, status.Strength, damageOpts{Source: "burn", IgnoreArmor: true}, 0)
		}
	}
}

// tickBleed applies every bleed status on one fighter at their action slot:
// strength damage through the armor step like an attack.
func (f *Fight) tickBleed(s Side) {
	for _, status := range f.fighters[s].statuses {
		if status.Name == "bleed" {
			f.applyDamage(s, s, status.Strength, damageOpts{Source: "bleed"}, 0)
		}
	}
}

// tickStatuses counts every active status down by one at the end of a turn
// and removes the ones that ran out with an expire event.
func (f *Fight) tickStatuses() {
	for s := Side(0); s <= 1; s++ {
		st := &f.fighters[s]
		kept := make([]activeStatus, 0, len(st.statuses))
		for _, status := range st.statuses {
			status.Turns--
			if status.Turns <= 0 {
				f.emit(Event{Kind: EventExpire, Actor: s, Target: s, Status: status.Name})
				continue
			}
			kept = append(kept, status)
		}
		st.statuses = kept
	}
}

// guardStrength sums the guard statuses on one fighter: the percentage an
// incoming attack or script hit is reduced by.
func (f *Fight) guardStrength(s Side) int {
	total := 0
	for _, status := range f.fighters[s].statuses {
		if status.Name == "guard" {
			total += status.Strength
		}
	}
	return total
}

// statusStatMod returns the net percentage modifier the fighter's buff and
// debuff statuses apply to one stat (damage, armor, speed or healing).
func (f *Fight) statusStatMod(s Side, stat string) int {
	net := 0
	for _, status := range f.fighters[s].statuses {
		switch {
		case status.Name == "buff" && status.Stat == stat:
			net += status.Strength
		case status.Name == "debuff" && status.Stat == stat:
			net -= status.Strength
		}
	}
	return net
}

// applyStatPct scales one stat by a net percentage modifier, floored at 0.
func applyStatPct(value, pct int) int {
	return max(value+(value*pct)/100, 0)
}
