package duel

import (
	"errors"
	"fmt"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// The check's fixed fight parameters: every card is smoke-tested at these
// stats against the dummy, three seeds on each side.
const (
	checkLevel  int64   = 10
	checkIV     float64 = 50
	checkRarity int     = 0
	checkBuffs  int     = 0
)

// checkSeeds are the seeds each side's three fights run with.
var checkSeeds = [3]uint64{1, 2, 3}

// dummyCard is the reference opponent Check fights every card against: 4
// plain attacks, no script, and stats close to the real cards' averages.
func dummyCard() *cards.Card {
	return &cards.Card{
		ID:   "dummy",
		Name: "Dummy",
		BaseStats: cards.BaseStats{
			Health: 180,
			Aura:   82,
			Armor:  23,
			Damage: 50,
			Speed:  5,
		},
		Attacks: []cards.Attack{
			{ID: "dummy_smash", Name: "Dummy Smash", Power: 90, Speed: 10},
			{ID: "dummy_jab", Name: "Dummy Jab", Power: 45, Speed: 25},
			{ID: "dummy_breather", Name: "Dummy Breather", Power: 0, Speed: 30, AuraGain: 15},
			{ID: "dummy_finisher", Name: "Dummy Finisher", Power: 95, Speed: 5, AuraCost: 20},
		},
	}
}

// checkPlayer drives the card under test: it picks the first legal choice it
// has not used yet in this fight, and otherwise cycles round-robin through
// the legal choices.
type checkPlayer struct {
	used map[string]bool
	next int // round-robin position once every legal choice has been used
}

func newCheckPlayer() *checkPlayer {
	return &checkPlayer{used: make(map[string]bool)}
}

func (p *checkPlayer) pick(choices []Choice) (Choice, error) {
	if len(choices) == 0 {
		return Choice{}, errors.New("no legal choices")
	}
	for _, c := range choices {
		if !p.used[choiceID(c)] {
			p.used[choiceID(c)] = true
			return c, nil
		}
	}
	c := choices[p.next%len(choices)]
	p.next++
	p.used[choiceID(c)] = true
	return c, nil
}

// Check smoke-tests every card: it compiles the library, then runs each card
// through 3 fights on each side against a dummy, at fixed stats and seeds,
// with every choice exercised. A card that misbehaves at runtime — anything
// a compile cannot catch — comes back as an error naming the card, joined
// with errors.Join.
func Check(cs map[string]*cards.Card, rules Rules) error {
	lib, err := NewLibrary(cs, rules)
	if err != nil {
		return err
	}

	ids := make([]string, 0, len(cs))
	for id := range cs {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var errs []error
	for _, id := range ids {
		card := cs[id]
		for _, a := range card.Attacks {
			if a.Clash == "" || a.Clash == cards.ClashNone {
				continue
			}
			if _, ok := rules.Clash.Beats[a.Clash]; !ok {
				errs = append(errs, fmt.Errorf("card %s: attack %s: unknown clash type %q", card.ID, a.ID, a.Clash))
			}
		}
		stats := cards.ComputeStats(card, checkLevel, checkIV, checkRarity, checkBuffs)
		for _, side := range [2]Side{SideA, SideB} {
			for _, seed := range checkSeeds {
				if err := checkFight(lib, card, stats, side, seed, rules); err != nil {
					// A ScriptError already names its card.
					var se *ScriptError
					if !errors.As(err, &se) {
						err = fmt.Errorf("card %s: %w", card.ID, err)
					}
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// checkFight runs one smoke-test fight: the card under test on the given
// side against the dummy, played to its end.
func checkFight(lib *Library, card *cards.Card, stats cards.Stats, side Side, seed uint64, rules Rules) error {
	under, err := lib.Fighter(card.ID, stats)
	if err != nil {
		return err
	}
	dummy := dummyCard()
	ref := NewFighter(dummy, cards.ComputeStats(dummy, checkLevel, checkIV, checkRarity, checkBuffs))

	a, b := under, ref
	if side == SideB {
		a, b = b, a
	}
	f, err := New(a, b, seed, rules)
	if err != nil {
		return err
	}

	player := newCheckPlayer()
	for {
		underChoice, err := player.pick(f.Choices(side))
		if err != nil {
			return fmt.Errorf("turn %d: %w", f.turn+1, err)
		}
		dummyChoices := f.Choices(other(side))
		if len(dummyChoices) == 0 {
			return fmt.Errorf("turn %d: dummy has no legal choices", f.turn+1)
		}
		choices := [2]Choice{underChoice, dummyChoices[0]}
		if side == SideB {
			choices[0], choices[1] = choices[1], choices[0]
		}
		if _, err := f.Resolve(choices[0], choices[1]); err != nil {
			return err
		}
		if _, over := f.Result(); over {
			return nil
		}
	}
}
