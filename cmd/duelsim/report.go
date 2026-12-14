package main

import (
	"fmt"
	"io"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/duel"
)

var reasonNames = map[duel.EndReason]string{
	duel.EndNone:        "end",
	duel.EndKnockout:    "knockout",
	duel.EndTurnCap:     "turn cap",
	duel.EndScriptError: "script error",
}

// printFightHeader prints the matchup line and both fighters' computed stats.
func printFightHeader(w io.Writer, names [2]string, fa, fb duel.Fighter, seed uint64, policyName string, opts simOpts) {
	fmt.Fprintf(w, "fight %s vs %s  seed %d  policy %s  level %d iv %v rarity %d buffs %d\n",
		names[0], names[1], seed, policyName, opts.level, opts.iv, opts.rarity, opts.buffs)
	width := max(len(names[0]), len(names[1]))
	for _, pair := range [][2]any{{names[0], fa}, {names[1], fb}} {
		s := pair[1].(duel.Fighter).Stats
		fmt.Fprintf(w, "%-*s  hp %d  aura %d  armor %d  dmg %d  heal %d  spd %d\n",
			width, pair[0].(string), s.Health, s.Aura, s.Armor, s.Damage, s.Healing, s.Speed)
	}
	fmt.Fprintln(w)
}

// renderEvent writes one event as one aligned row.
func renderEvent(w io.Writer, ev duel.Event, names [2]string) {
	subject, detail := eventText(ev, names)
	width := max(len(names[0]), len(names[1]))
	fmt.Fprintf(w, "%4d  %-9s  %s->%-*s  %-14s%s\n",
		ev.Turn, ev.Kind, names[ev.Actor], width, names[ev.Target], subject, detail)
}

// eventText picks the subject and detail columns for one event.
func eventText(ev duel.Event, names [2]string) (subject, detail string) {
	switch ev.Kind {
	case duel.EventAction:
		return ev.Attack, ""
	case duel.EventStunned:
		return "", "action lost to stun"
	case duel.EventDodge:
		return ev.Attack, "dodged"
	case duel.EventDamage:
		sub := ev.Attack
		if sub == "" {
			sub = ev.Source
		}
		return sub, fmt.Sprintf("-%d (aura %d, health %d)", ev.Amount, ev.AuraDamage, ev.HealthDamage)
	case duel.EventHeal:
		return attackOrSource(ev), fmt.Sprintf("+%d", ev.Amount)
	case duel.EventAura:
		return attackOrSource(ev), fmt.Sprintf("%+d", ev.Amount)
	case duel.EventStatus:
		return ev.Status, fmt.Sprintf("strength %d", ev.Amount)
	case duel.EventExpire:
		return ev.Status, "expired"
	case duel.EventLog:
		return attackOrSource(ev), ev.Text
	case duel.EventKnockout:
		return "", fmt.Sprintf("%s is down", names[ev.Target])
	default: // turn, end
		return "", ""
	}
}

// attackOrSource names an event after the attack that caused it, or its
// source when there is no attack (regen, burn, bleed, script).
func attackOrSource(ev duel.Event) string {
	if ev.Attack != "" {
		return ev.Attack
	}
	return ev.Source
}

// renderResult writes the fight's outcome.
func renderResult(w io.Writer, res duel.Result, names [2]string) {
	reason, ok := reasonNames[res.Reason]
	if !ok {
		reason = "end"
	}
	switch {
	case res.Winner == 0 || res.Winner == 1:
		fmt.Fprintf(w, "result: %s (side %d) wins in %d turns (%s)\n", names[res.Winner], res.Winner, res.Turns, reason)
	default:
		fmt.Fprintf(w, "result: draw in %d turns (%s)\n", res.Turns, reason)
	}
}

// renderBench writes the bench table: win % per side, draw %, average turns,
// and each side's damage taken by source.
func renderBench(w io.Writer, res pairResult, names [2]string, n int, policyName string, opts simOpts) {
	fmt.Fprintf(w, "bench %s vs %s  policy %s  %d fights  seeds 1..%d  level %d iv %v rarity %d buffs %d\n",
		names[0], names[1], policyName, n, n, opts.level, opts.iv, opts.rarity, opts.buffs)
	fmt.Fprintln(w)

	width := max(len(names[0]), len(names[1]), len("side"))
	avgTurns := 0.0
	if n > 0 {
		avgTurns = float64(res.turnSum) / float64(n)
	}
	fmt.Fprintf(w, "%-*s  %8s  %8s  %10s\n", width, "side", "wins", "draws", "avg turns")
	for i, name := range names {
		fmt.Fprintf(w, "%-*s  %7.1f%%  %7.1f%%  %10.1f\n",
			width, name, 100*float64(res.wins[i])/float64(n), 100*float64(res.draws)/float64(n), avgTurns)
	}

	sources := damageSources(res.taken)
	if len(sources) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "damage taken, share by source")
	fmt.Fprintf(w, "%-*s", width, "side")
	for _, src := range sources {
		fmt.Fprintf(w, "  %*s", max(len(src), 6), src)
	}
	fmt.Fprintln(w)
	for i, name := range names {
		fmt.Fprintf(w, "%-*s", width, name)
		for _, src := range sources {
			fmt.Fprintf(w, "  %*s", max(len(src), 6), share(res.taken[i][src], res.taken[i]))
		}
		fmt.Fprintln(w)
	}
}

// renderMatrix writes the row-vs-column win % table for every card.
func renderMatrix(w io.Writer, ids, cols []string, cells [][]float64, n int, policyName string, rules duel.Rules, opts simOpts) {
	fmt.Fprintf(w, "matrix  policy %s  %d fights per matchup  seeds 1..%d  level %d iv %v rarity %d buffs %d  clash bonus %d%% types %d\n",
		policyName, n, n, opts.level, opts.iv, opts.rarity, opts.buffs, rules.Clash.BonusPct, len(rules.Clash.Beats))
	fmt.Fprintln(w, "cell: row card's win % against the column card (draws not shown)")
	fmt.Fprintln(w)

	width := len("card")
	cellWidth := len("100.0%")
	for _, id := range ids {
		width = max(width, len(id))
	}
	for _, id := range cols {
		cellWidth = max(cellWidth, len(id))
	}
	fmt.Fprintf(w, "%-*s", width, "card")
	for _, id := range cols {
		fmt.Fprintf(w, "  %*s", cellWidth, id)
	}
	fmt.Fprintln(w)
	for i, row := range ids {
		fmt.Fprintf(w, "%-*s", width, row)
		for j, col := range cols {
			if row == col {
				fmt.Fprintf(w, "  %*s", cellWidth, "-")
				continue
			}
			fmt.Fprintf(w, "  %*s", cellWidth, fmt.Sprintf("%.1f%%", cells[i][j]))
		}
		fmt.Fprintln(w)
	}
}

// canonicalSources orders the common damage sources; anything else follows,
// sorted.
var canonicalSources = []string{"attack", "semblance", "burn", "bleed", "script"}

// damageSources lists the sources that dealt damage, canonical order first.
func damageSources(taken [2]map[string]int) []string {
	seen := make(map[string]bool)
	for _, m := range taken {
		for k := range m {
			seen[k] = true
		}
	}
	out := make([]string, 0, len(seen))
	for _, s := range canonicalSources {
		if seen[s] {
			out = append(out, s)
			delete(seen, s)
		}
	}
	rest := make([]string, 0, len(seen))
	for k := range seen {
		rest = append(rest, k)
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// share formats one value's percentage of a total, as a right-padded string.
func share(value int, total map[string]int) string {
	sum := 0
	for _, v := range total {
		sum += v
	}
	if sum == 0 {
		return "0.0%"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(value)/float64(sum))
}
