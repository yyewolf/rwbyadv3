package dice

import "github.com/yyewolf/lootkit"

// source hands the shared dice to lootkit tables. Every value goes through
// the locked source, so tables may roll from many goroutines at once, and
// Seed replays them like any other roll.
type source struct{}

func (source) Uint64() uint64 { return r.Uint64() }

// Source returns the shared dice as a lootkit source, for live loot rolls.
func Source() lootkit.Source { return source{} }
