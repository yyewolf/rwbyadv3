package duels

import (
	"errors"
	"fmt"
	"sync"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrCardMissing reports that a fighter snapshot names a card the cards repo
// no longer has. The duel ends as a draw with reason script_error.
var ErrCardMissing = errors.New("duels: a fighter's card no longer exists")

// FightCache maps duel ids to their running fight. On a miss — a restart or
// an eviction — the fight is rebuilt from the stored snapshot by replaying
// the resolved choices: same seed and choices give identical state, which
// the engine guarantees and tests.
//
// A fight is only ever touched by one goroutine at a time: the choice writes
// serialise on the duel's database row lock, and the timeout worker takes
// the same lock. The cache guards its map only.
type FightCache struct {
	mu  sync.Mutex
	m   map[string]*duel.Fight
	lib *duel.Library
}

// NewFightCache builds a cache over a compiled card library.
func NewFightCache(lib *duel.Library) *FightCache {
	return &FightCache{m: make(map[string]*duel.Fight), lib: lib}
}

// Get returns the fight of a duel, rebuilding it when it is not cached.
func (c *FightCache) Get(d *models.Duel) (*duel.Fight, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if f, ok := c.m[d.ID.String()]; ok {
		return f, nil
	}

	f, err := c.rebuild(d)
	if err != nil {
		return nil, err
	}
	c.m[d.ID.String()] = f

	return f, nil
}

// Forget drops a duel's fight. The next Get rebuilds it from the stored row,
// which is the source of truth.
func (c *FightCache) Forget(id fmt.Stringer) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.m, id.String())
}

// rebuild builds a fresh fight by replaying the stored choices.
func (c *FightCache) rebuild(d *models.Duel) (*duel.Fight, error) {
	return BuildFight(c.lib, d.Fighters.V, d.Seed, d.Choices.V)
}

// BuildFight builds a fresh fight from stored fighter snapshots, a seed and
// the resolved choices, replaying the choices to reach the stored state:
// same seed and choices give identical state, which the engine guarantees
// and tests. A snapshot naming a missing card reports ErrCardMissing.
func BuildFight(lib *duel.Library, fighters []models.DuelFighter, seed int64, choices []models.DuelChoices) (*duel.Fight, error) {
	f, _, err := replayFight(lib, fighters, seed, choices, false)
	return f, err
}

// replayFight is the replay loop BuildFight and Replay share. With collect
// set it also returns each replayed turn's events.
func replayFight(lib *duel.Library, fighters []models.DuelFighter, seed int64, choices []models.DuelChoices, collect bool) (*duel.Fight, [][]duel.Event, error) {
	fa, fb, err := buildFighters(lib, fighters)
	if err != nil {
		return nil, nil, err
	}

	f, err := duel.New(fa, fb, uint64(seed), duel.DefaultRules())
	if err != nil {
		return nil, nil, fmt.Errorf("duels: build fight: %w", err)
	}

	var turns [][]duel.Event
	for _, pair := range choices {
		events, err := f.Resolve(ParseChoice(pair[0]), ParseChoice(pair[1]))
		if err != nil {
			return nil, nil, fmt.Errorf("duels: replay turn %d: %w", len(choices), err)
		}
		if collect {
			turns = append(turns, events)
		}
		if _, over := f.Result(); over {
			break
		}
	}

	return f, turns, nil
}

// buildFighters builds both fighters from the stored snapshots. The live
// card defs come from the library's cards, loaded at startup.
func buildFighters(lib *duel.Library, snapshots []models.DuelFighter) (duel.Fighter, duel.Fighter, error) {
	if len(snapshots) != 2 {
		return duel.Fighter{}, duel.Fighter{}, fmt.Errorf("duels: %d fighter snapshots", len(snapshots))
	}

	out := make([]duel.Fighter, 2)
	for i, snap := range snapshots {
		def := cards.Cards[snap.CardType]
		if def == nil {
			return duel.Fighter{}, duel.Fighter{}, ErrCardMissing
		}
		f, err := lib.Fighter(snap.CardType, cards.ComputeStats(def, snap.Level, snap.IV, snap.Rarity, snap.Buffs))
		if err != nil {
			return duel.Fighter{}, duel.Fighter{}, fmt.Errorf("duels: build fighter %d: %w", i, err)
		}
		out[i] = f
	}

	return out[0], out[1], nil
}

// ParseChoice reads a stored or component-carried choice string.
func ParseChoice(s string) duel.Choice {
	if s == choiceSemblance {
		return duel.Choice{Semblance: true}
	}
	return duel.Choice{Attack: s}
}

// ChoiceString writes a choice as the string the row and the components carry.
func ChoiceString(c duel.Choice) string {
	if c.Semblance {
		return choiceSemblance
	}
	return c.Attack
}

// Legal reports whether a choice is among a side's legal choices now.
func Legal(f *duel.Fight, side duel.Side, c duel.Choice) bool {
	for _, have := range f.Choices(side) {
		if have == c {
			return true
		}
	}
	return false
}
