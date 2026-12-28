package live

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the real-time combat rules: every tuning constant, the
// skills cards turn into, the Grimm a card becomes, the loot formulas, and
// two seeded replays — a bot playing a whole dungeon floor room by room,
// and a bot fighting a practice arena boss. Any change to how a Grimm
// moves, aims, hits or drops, or to how the player's skills land, moves a
// line of the replays.
func TestRulebook(t *testing.T) {
	loadCards(t)
	b := rulebook.New()

	b.Section("Constants")
	b.Consts(t, ".")

	b.Section("Skills of a card (name kind shape power cooldown)")
	for _, id := range []string{"ruby", "weiss-schnee", "nora", "adam", "beowolf", "nevermore", "nuckelavee"} {
		def := cards.Cards[id]
		var parts []string
		for _, s := range skillsFor(def) {
			parts = append(parts, fmt.Sprintf("%s/%s/%s/%d/%gs", s.Name, s.Kind, s.Shape, s.Power, s.Cooldown))
		}
		b.Rule(id, strings.Join(parts, ", "))
	}

	b.Section("A level 20, IV 70, rarity 2 player")
	f := NewFight(fighter("boss", "beowolf"), Options{Seed: 1, Practice: true})
	f.Join(fighter("p", "ruby"))
	p := f.players["p"]
	b.Rule("ruby", fmt.Sprintf("hp %g aura %g damage %g armor %g healing %g speed %g", p.MaxHP, p.MaxAura, p.damage, p.armor, p.healing, p.speed))

	b.Section("Grimm by marker body at level 20 (hp damage armor radius)")
	for _, id := range []string{"beowolf", "nevermore", "nuckelavee", "boarbatusk"} {
		e := newEnemy(1, cards.Cards[id], 20, runIV, runRarity, "beast")
		st := cards.ComputeStats(cards.Cards[id], 20, runIV, runRarity, 0)
		b.Rule(id, fmt.Sprintf("%g %g %g %g (%s)", float64(st.Health)*enemyHPScale, e.damage*enemyDamageScale, e.armor, e.R, e.Body))
	}

	b.Section("Loot scale by room difficulty")
	for d := 0; d <= 3; d++ {
		b.Rule(fmt.Sprint("difficulty ", d), lootScale(d))
	}

	b.Section("Marker loot at difficulty 0")
	for _, m := range []byte{'g', '$', 'C', 'o', '*'} {
		b.Linef("marker %c:", m)
		b.Lines(lootkit.Explain(markerTable(m, lootScale(0), false)))
	}
	b.Linef("secret room:")
	b.Lines(lootkit.Explain(secretTable()))

	rulebook.Check(t, "rules", b)

	rulebook.CheckString(t, "dungeon_replay", dungeonReplay(t, 1))
	rulebook.CheckString(t, "arena_replay", arenaReplay(t))
}

// botStep plays one tick for the player: roll out of a telegraph it stands
// in, else walk to the nearest live enemy, face it and use the first skill
// off cooldown, and the semblance once it is full.
func botStep(w *World, id string) {
	p := w.players[id]
	if p == nil || p.down > 0 {
		return
	}
	var target *enemy
	for _, e := range w.liveEnemies() {
		if target == nil || e.Pos.dist(p.Pos) < target.Pos.dist(p.Pos) {
			target = e
		}
	}
	if target == nil {
		w.Input(id, Input{T: "mv"})
		return
	}
	to := target.Pos.sub(p.Pos).norm()
	for _, tg := range w.teles {
		if inside(tg, p.Pos, playerRadius) && p.rollCD <= 0 {
			away := p.Pos.sub(vec{tg.X, tg.Y}).norm()
			w.Input(id, Input{T: "mv", X: away.X, Y: away.Y, FX: to.X, FY: to.Y})
			w.Input(id, Input{T: "roll"})
			return
		}
	}
	move := vec{}
	if target.Pos.dist(p.Pos) > target.R+40 {
		move = to
	}
	w.Input(id, Input{T: "mv", X: move.X, Y: move.Y, FX: to.X, FY: to.Y})
	if p.charge >= semblanceFull {
		w.Input(id, Input{T: "sem"})
	}
	for i := range p.Skills {
		if p.cds[i] <= 0 {
			w.Input(id, Input{T: "sk", I: i, FX: to.X, FY: to.Y})
			break
		}
	}
}

func fmtEvents(sb *strings.Builder, at float64, evs []event) {
	for _, ev := range evs {
		fmt.Fprintf(sb, "%.2f %s id=%d n=%d at=%.0f,%.0f\n", at, ev.K, ev.ID, ev.N, ev.X, ev.Y)
	}
}

func status(w *World) string {
	var parts []string
	for _, p := range w.playersSorted() {
		parts = append(parts, fmt.Sprintf("p%d hp=%.0f aura=%.0f charge=%.0f at=%.0f,%.0f", p.ID, p.HP, p.Aura, p.charge, p.Pos.X, p.Pos.Y))
	}
	for _, e := range w.liveEnemies() {
		parts = append(parts, fmt.Sprintf("e%d %s hp=%.0f %s at=%.0f,%.0f", e.ID, e.Card, e.HP, e.state, e.Pos.X, e.Pos.Y))
	}
	return strings.Join(parts, " | ")
}

// dungeonReplay plays the floor of seed room by room, the boss last: the
// bot enters each room, fights for at most 40 s, then walks over every
// pickup. It logs every event, a status line every second, and the loot.
func dungeonReplay(t *testing.T, seed int64) string {
	floor := dungeons.Generate(seed)
	r := NewRun(fighter("p", "ruby"), floor, nil)
	var sb strings.Builder
	order := make([]int, 0, len(floor.Rooms))
	for _, fr := range floor.Rooms[1:] {
		if fr.Index != floor.Boss {
			order = append(order, fr.Index)
		}
	}
	order = append(order, floor.Boss)
	for _, i := range order {
		if r.Over() {
			break
		}
		fr := floor.Rooms[i]
		enterRoomByAnyDoor(t, r, i)
		fmt.Fprintf(&sb, "== room %d %s %s\n", i, fr.Role, fr.Template.Name)
		fmt.Fprintf(&sb, "enter: %s\n", status(r.World))
		for k := 1; k <= 40*tickRate && !r.Over(); k++ {
			botStep(r.World, "p")
			r.Step(tick)
			at := float64(k) / tickRate
			fmtEvents(&sb, at, r.events)
			if k%tickRate == 0 {
				fmt.Fprintf(&sb, "%.0fs: %s\n", at, status(r.World))
			}
			if len(r.liveEnemies()) == 0 && k%tickRate == 0 {
				break
			}
		}
		// Walk over everything left on the floor.
		loot := append([]pickup(nil), r.loot...)
		sort.Slice(loot, func(a, b int) bool { return loot[a].ID+loot[a].Kind < loot[b].ID+loot[b].Kind })
		for _, pk := range loot {
			if r.Over() {
				break
			}
			r.players["p"].Pos = pk.Pos
			r.Step(tick)
			fmtEvents(&sb, -1, r.events)
		}
		liens, boxes := r.Loot()
		fmt.Fprintf(&sb, "left: cleared=%v phase=%s liens=%d boxes=%s\n", r.cleared[i], r.phase, liens, rulebook.Format(boxes))
	}
	fmt.Fprintf(&sb, "== end: phase=%s won=%v\n", r.phase, r.Won())
	for _, tk := range r.taken {
		fmt.Fprintf(&sb, "taken %s %s %d\n", tk.ID, tk.Kind, tk.Amount)
	}
	return sb.String()
}

// arenaReplay has the bot fight a practice Beowolf boss for 60 s.
func arenaReplay(t *testing.T) string {
	f := NewFight(fighter("boss", "beowolf"), Options{Seed: 7, Practice: true})
	f.Join(fighter("p", "ruby"))
	var sb strings.Builder
	fmt.Fprintf(&sb, "start: %s\n", status(f.World))
	for k := 1; k <= 60*tickRate; k++ {
		botStep(f.World, "p")
		f.Step(tick)
		at := float64(k) / tickRate
		fmtEvents(&sb, at, f.events)
		if k%tickRate == 0 {
			fmt.Fprintf(&sb, "%.0fs: phase=%s rounds=%d %s\n", at, f.phase, f.rounds, status(f.World))
		}
	}
	if math.IsNaN(f.boss.HP) {
		t.Fatal("boss health is NaN")
	}
	return sb.String()
}
