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
	fa, fb, err := c.fighters(d)
	if err != nil {
		return nil, err
	}

	f, err := duel.New(fa, fb, uint64(d.Seed), duel.DefaultRules())
	if err != nil {
		return nil, fmt.Errorf("duels: build fight: %w", err)
	}

	for _, pair := range d.Choices.V {
		if _, err := f.Resolve(parseChoice(pair[0]), parseChoice(pair[1])); err != nil {
			return nil, fmt.Errorf("duels: replay turn %d: %w", len(d.Choices.V), err)
		}
		if _, over := f.Result(); over {
			break
		}
	}

	return f, nil
}

// fighters builds both fighters from the stored snapshot. The live card defs
// come from the library's cards, loaded at startup.
func (c *FightCache) fighters(d *models.Duel) (duel.Fighter, duel.Fighter, error) {
	snapshots := d.Fighters.V
	if len(snapshots) != 2 {
		return duel.Fighter{}, duel.Fighter{}, fmt.Errorf("duels: duel %s has %d fighter snapshots", d.ID, len(snapshots))
	}

	out := make([]duel.Fighter, 2)
	for i, snap := range snapshots {
		def := cards.Cards[snap.CardType]
		if def == nil {
			return duel.Fighter{}, duel.Fighter{}, ErrCardMissing
		}
		f, err := c.lib.Fighter(snap.CardType, cards.ComputeStats(def, snap.Level, snap.IV, snap.Rarity, snap.Buffs))
		if err != nil {
			return duel.Fighter{}, duel.Fighter{}, fmt.Errorf("duels: build fighter %d: %w", i, err)
		}
		out[i] = f
	}

	return out[0], out[1], nil
}

// parseChoice reads a stored or component-carried choice string.
func parseChoice(s string) duel.Choice {
	if s == choiceSemblance {
		return duel.Choice{Semblance: true}
	}
	return duel.Choice{Attack: s}
}

// choiceString writes a choice as the string the row and the components carry.
func choiceString(c duel.Choice) string {
	if c.Semblance {
		return choiceSemblance
	}
	return c.Attack
}

// legal reports whether a choice is among a side's legal choices now.
func legal(f *duel.Fight, side duel.Side, c duel.Choice) bool {
	for _, have := range f.Choices(side) {
		if have == c {
			return true
		}
	}
	return false
}
