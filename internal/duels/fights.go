package duels

import (
	"errors"
	"fmt"
	"sync"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrCardMissing reports that a fighter snapshot names a card the cards repo
// no longer has. The duel ends as a draw with reason script_error.
var ErrCardMissing = errors.New("duels: a fighter's card no longer exists")

// FightCache keeps the running fights by the id of their row, for the duels
// and the Grimm fights alike. A fight it does not hold, or holds at another
// turn than the row's, is rebuilt from the row by replaying the resolved
// choices: same seed and choices give identical state, which the engine
// guarantees and tests.
//
// A cached fight may only be touched under its row's lock: the picks and the
// timeout worker take it. The cache guards its map only; whoever just wants
// to look at a fight builds their own with BuildFight.
type FightCache struct {
	mu  sync.Mutex
	m   map[uuid.UUID]*duel.Fight
	lib *duel.Library
}

// NewFightCache builds a cache over a compiled card library.
func NewFightCache(lib *duel.Library) *FightCache {
	return &FightCache{m: make(map[uuid.UUID]*duel.Fight), lib: lib}
}

// Get returns the fight of a row, at the turn its choices lead to.
func (c *FightCache) Get(id uuid.UUID, fighters []models.DuelFighter, seed int64, choices []models.DuelChoices) (*duel.Fight, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Another process may have played turns since this one cached the fight.
	if f, ok := c.m[id]; ok && len(f.History(duel.SideA)) == len(choices) {
		return f, nil
	}

	f, err := BuildFight(c.lib, fighters, seed, choices)
	if err != nil {
		return nil, err
	}
	c.m[id] = f

	return f, nil
}

// Forget drops a fight. The next Get rebuilds it from the stored row, which
// is the source of truth.
func (c *FightCache) Forget(id uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.m, id)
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
