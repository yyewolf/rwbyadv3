package duel

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the duel rules: the default ruleset, the formulas the
// turn resolution applies and the outcome of every card of the library
// against the dummy. A card's script, a status or the turn order changing
// moves at least one fight below.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	r := DefaultRules()

	b.Section("Default rules")
	b.Rule("aura regen per turn (% of max)", r.AuraRegenPct)
	b.Rule("dodge base %", r.DodgeBase)
	b.Rule("dodge per speed point of advantage %", r.DodgePerSpeed)
	b.Rule("dodge cap %", r.DodgeCap)
	b.Rule("turn cap", r.TurnCap)
	b.Rule("script step limit", r.StepLimit)
	b.Rule("script hook depth", r.HookDepth)

	b.Section("Clash")
	for _, t := range r.Clash.Types() {
		b.Rule("beats "+t, strings.Join(r.Clash.Beats[t], ","))
	}
	b.Rule("bonus %", r.Clash.BonusPct)
	b.Rule("first strike", r.Clash.FirstStrike)

	b.Section("Dodge chance by defender speed − attacker speed")
	for diff := -5; diff <= 15; diff++ {
		a := mkFighter("a", mkStats(100, 0, 0, 10, 0, 10), cards.Attack{ID: "hit", Power: 100})
		d := mkFighter("d", mkStats(100, 0, 0, 10, 0, 10+diff), idleAttack())
		f := newFight(t, a, d, 1, r)
		chance := r.DodgeBase + r.DodgePerSpeed*(f.stats(1).Speed-f.stats(0).Speed)
		b.Rule(fmt.Sprintf("diff %+d", diff), fmt.Sprintf("%d%%", min(max(chance, 0), r.DodgeCap)))
	}

	b.Section("Damage pipeline: 100 power × 100 damage into armor, guard and aura")
	for _, armor := range []int{0, 10, 25, 50, 100} {
		for _, guard := range []int{0, 40, 100} {
			for _, aura := range []int{0, 30} {
				rules := testRules()
				a := mkFighter("a", mkStats(500, 0, 0, 100, 0, 50), cards.Attack{ID: "hit", Power: 100})
				d := mkFighter("d", mkStats(500, aura, armor, 0, 0, 0), idleAttack())
				f := newFight(t, a, d, 1, rules)
				if guard > 0 {
					f.applyStatus(1, "guard", guard, 5)
				}
				f.pending = nil
				evs, err := f.Resolve(Choice{Attack: "hit"}, Choice{Attack: "idle"})
				if err != nil {
					t.Fatal(err)
				}
				for _, ev := range eventsOfKind(evs, EventDamage) {
					b.Linef("armor %d guard %d aura %d -> %d (aura %d, health %d)", armor, guard, aura, ev.Amount, ev.AuraDamage, ev.HealthDamage)
				}
			}
		}
	}

	b.Section("Stat modifiers: buff/debuff % on 50")
	for _, pct := range []int{-150, -100, -50, -25, 0, 25, 50, 100} {
		b.Rule(fmt.Sprintf("%+d%%", pct), applyStatPct(50, pct))
	}

	b.Section("Dummy (the reference opponent)")
	dummy := dummyCard()
	b.Rule("stats", fmt.Sprintf("%+v", dummy.BaseStats))
	for _, a := range dummy.Attacks {
		b.Rule("attack "+a.ID, fmt.Sprintf("power=%d speed=%d aura=-%d/+%d", a.Power, a.Speed, a.AuraCost, a.AuraGain))
	}
	b.Rule("fights at level/iv/rarity/buffs", fmt.Sprint(checkLevel, " ", checkIV, " ", checkRarity, " ", checkBuffs))

	cs := loadLibrary(t)
	b.Section("Clash type of every attack: card attack -> type")
	for _, id := range sortedIDs(cs) {
		for i := range cs[id].Attacks {
			a := &cs[id].Attacks[i]
			b.Linef("%s %s -> %s", id, a.ID, ClashType(a))
		}
	}

	b.Section("Every card against the dummy: side seed -> winner reason turns | hp/aura card, hp/aura dummy | events")
	lib, err := NewLibrary(cs, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range sortedIDs(cs) {
		for _, side := range [2]Side{SideA, SideB} {
			for _, seed := range checkSeeds {
				f, log := playDummy(t, lib, cs[id], side, seed, r)
				res, _ := f.Result()
				under, ref := f.Snapshot(side), f.Snapshot(other(side))
				b.Linef("%s %s %d -> %d %d %d | %d/%d, %d/%d | %s", id, "AB"[side:side+1], seed,
					res.Winner, res.Reason, res.Turns, under.Health, under.Aura, ref.Health, ref.Aura, countKinds(log))
			}
		}
	}
	rulebook.Check(t, "rules", b)

	// The full event log of a few fights, so a mechanic's change shows
	// exactly where it lands.
	replay := rulebook.New()
	for _, id := range []string{"ruby", "weiss-schnee", "adam", "nora", "pyrrha-nikos", "nevermore"} {
		if cs[id] == nil {
			t.Fatalf("no card %s", id)
		}
		replay.Section(id + " vs dummy, side A, seed 1")
		_, log := playDummy(t, lib, cs[id], SideA, 1, r)
		for _, ev := range log {
			replay.Linef("%s", fmtEvent(ev))
		}
	}
	rulebook.Check(t, "replays", replay)
}

func loadLibrary(t *testing.T) map[string]*cards.Card {
	t.Helper()
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}
	return cs
}

func sortedIDs(cs map[string]*cards.Card) []string {
	ids := make([]string, 0, len(cs))
	for id := range cs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// playDummy plays one card against the dummy the way Check does, and
// returns the fight and all its events.
func playDummy(t *testing.T, lib *Library, card *cards.Card, side Side, seed uint64, r Rules) (*Fight, []Event) {
	t.Helper()
	under, err := lib.Fighter(card.ID, cards.ComputeStats(card, checkLevel, checkIV, checkRarity, checkBuffs))
	if err != nil {
		t.Fatal(err)
	}
	dummy := dummyCard()
	ref := NewFighter(dummy, cards.ComputeStats(dummy, checkLevel, checkIV, checkRarity, checkBuffs))
	a, bb := under, ref
	if side == SideB {
		a, bb = bb, a
	}
	f, err := New(a, bb, seed, r)
	if err != nil {
		t.Fatal(err)
	}
	var log []Event
	player := newCheckPlayer()
	for {
		mine, err := player.pick(f.Choices(side))
		if err != nil {
			t.Fatal(err)
		}
		choices := [2]Choice{mine, f.Choices(other(side))[0]}
		if side == SideB {
			choices[0], choices[1] = choices[1], choices[0]
		}
		evs, err := f.Resolve(choices[0], choices[1])
		log = append(log, evs...)
		if err != nil {
			t.Fatalf("%s: %v", card.ID, err)
		}
		if _, over := f.Result(); over {
			return f, log
		}
	}
}

func countKinds(evs []Event) string {
	n := map[string]int{}
	for _, ev := range evs {
		n[string(ev.Kind)]++
	}
	return rulebook.Format(n)
}

func fmtEvent(ev Event) string {
	s := fmt.Sprintf("t%d %s %d>%d", ev.Turn, ev.Kind, ev.Actor, ev.Target)
	for _, kv := range [][2]string{{"atk", ev.Attack}, {"status", ev.Status}, {"src", ev.Source}, {"text", ev.Text}} {
		if kv[1] != "" {
			s += " " + kv[0] + "=" + kv[1]
		}
	}
	if ev.Amount != 0 || ev.AuraDamage != 0 || ev.HealthDamage != 0 {
		s += fmt.Sprintf(" %d", ev.Amount)
	}
	if ev.AuraDamage != 0 || ev.HealthDamage != 0 {
		s += fmt.Sprintf(" (aura %d hp %d)", ev.AuraDamage, ev.HealthDamage)
	}
	return strings.TrimSpace(s)
}
