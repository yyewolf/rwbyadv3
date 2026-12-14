package pve

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duel/ai"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

// TestRulebook pins the Grimm fights: the constants, the Grimm's level and
// rarity rolls, the rewards, how a fight ends, and a greedy fight of every
// Grimm against a level-matched Ruby.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Constants")
	b.Consts(t, ".")

	b.Section("Grimm level from the card's over 10000 seeded rolls")
	for _, lvl := range []int64{1, 2, 10, 50} {
		rng := rand.New(rand.NewSource(1))
		seen := map[string]int{}
		for range 10_000 {
			seen[fmt.Sprint(GrimmLevel(lvl, rng))]++
		}
		b.Rule(fmt.Sprint("card level ", lvl), seen)
	}
	stats.Seed(1)
	rarity := map[string]int{}
	for range 10_000 {
		rarity[fmt.Sprint(rollGrimmRarity())]++
	}
	b.Rule("Grimm rarity over 10000 seeded rolls", rarity)
	b.Rule("Grimm snapshot", fmt.Sprintf("%+v", grimmSnapshotNoRarity()))

	b.Section("Rewards")
	for _, lvl := range []int64{1, 10, 50} {
		b.Rule(fmt.Sprint("liens for a level ", lvl, " Grimm"), liens(lvl))
	}
	for n := 0; n <= MaxRewardsPerDay; n++ {
		b.Rule(fmt.Sprint("reward share after ", n, " rewarded today (%)"), duels.RewardPercent(n, MaxRewardsPerDay))
	}

	b.Section("Endings")
	for _, r := range []duel.Result{{Winner: playerSide, Reason: duel.EndKnockout}, {Winner: grimmSide, Reason: duel.EndKnockout}, {Winner: -1, Reason: duel.EndTurnCap}, {Winner: playerSide, Reason: duel.EndScriptError}} {
		b.Rule(fmt.Sprintf("%+v", r), *finishFromEngine(State{}, r).Result)
	}
	s := State{}.MissedTurn()
	b.Rule("one missed turn", fmt.Sprint(s.Finished, " ", s.Missed))
	s = s.MissedTurn()
	b.Rule("two missed turns", fmt.Sprint(s.Finished, " ", *s.Result))
	b.Rule("a pick in between resets", State{}.MissedTurn().Picked().MissedTurn().Finished)

	b.Section("Greedy Ruby (level 10, IV 50, common) against every Grimm at its level, seed 1")
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := duel.NewLibrary(cs, duel.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range sortedGrimm(cs) {
		ruby, err := lib.Fighter("ruby", cards.ComputeStats(cs["ruby"], 10, 50, 0, 0))
		if err != nil {
			t.Fatal(err)
		}
		grimm, err := lib.Fighter(id, cards.ComputeStats(cs[id], 10, 50, 0, 0))
		if err != nil {
			t.Fatal(err)
		}
		f, err := duel.New(ruby, grimm, 1, duel.DefaultRules())
		if err != nil {
			t.Fatal(err)
		}
		var moves []string
		for {
			a, g := ai.Greedy(f, duel.SideA, cs["ruby"]), ai.Greedy(f, duel.SideB, cs[id])
			if _, err := f.Resolve(a, g); err != nil {
				t.Fatal(err)
			}
			if len(moves) < 6 {
				moves = append(moves, choiceName(a)+"/"+choiceName(g))
			}
			if res, over := f.Result(); over {
				pa, pg := f.Snapshot(duel.SideA), f.Snapshot(duel.SideB)
				b.Linef("%s: winner %d reason %d turns %d | ruby %d/%d grimm %d/%d | %v", id, res.Winner, res.Reason, res.Turns, pa.Health, pa.Aura, pg.Health, pg.Aura, moves)
				break
			}
		}
	}
	rulebook.Check(t, "rules", b)
}

func grimmSnapshotNoRarity() models.DuelFighter {
	s := grimmSnapshot("beowolf", 7)
	s.Rarity = 0
	return s
}

func choiceName(c duel.Choice) string {
	if c.Semblance {
		return "semblance"
	}
	return c.Attack
}

func sortedGrimm(cs map[string]*cards.Card) []string {
	var ids []string
	for id, def := range cs {
		if def.Type == cards.CardTypeGrimm {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
