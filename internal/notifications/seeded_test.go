package notifications

import (
	"math/rand/v2"

	"github.com/yyewolf/lootkit"
)

// seeded is the source this package's tests roll; seed restarts it from a
// fixed seed so a test replays the same rolls.
var seeded lootkit.Source = rand.NewPCG(1, 1)

func seed(n uint64) { seeded = rand.NewPCG(n, n) }
