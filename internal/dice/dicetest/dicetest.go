// Package dicetest scripts lootkit rolls for tests: each value a table
// consumes is chosen by the float it reads as, so a test says "the chance
// roll lands at 0.05" instead of probing for a seed that happens to.
package dicetest

import "github.com/yyewolf/lootkit"

// Top is the largest float a lootkit source can yield. A value at Top
// reaches the top of every Uniform and misses every Chance below 1.
const Top = 1 - 1.0/(1<<53)

type script struct {
	vals []uint64
	i    int
}

func (s *script) Uint64() uint64 {
	v := s.vals[s.i%len(s.vals)]
	s.i++
	return v
}

// At returns a source whose values read as fs, in turn, cycling. Each f
// must be in [0, 1).
func At(fs ...float64) lootkit.Source {
	s := &script{vals: make([]uint64, len(fs))}
	for i, f := range fs {
		s.vals[i] = uint64(f*(1<<53)) << 11
	}
	return s
}
