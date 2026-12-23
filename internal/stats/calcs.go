package stats

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

type Dice interface {
	roll() float64
}

// r is the dice every roll draws from. Commands, job workers and web handlers
// roll at the same time, so its source is locked.
var r = rand.New(&lockedSource{src: rand.NewSource(time.Now().UnixNano())})

// lockedSource makes a source safe for concurrent use: rand.New's own are not.
type lockedSource struct {
	mu  sync.Mutex
	src rand.Source
}

func (s *lockedSource) Int63() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.src.Int63()
}

func (s *lockedSource) Seed(seed int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.src.Seed(seed)
}

func Roll[K Dice](r K) (result float64) {
	result = r.roll()
	for result < 0 {
		result += math.Abs(reconciliation.roll())
	}
	for result > 100 {
		result -= math.Abs(reconciliation.roll())
	}
	return
}

// Seed restarts the dice from a fixed seed, so a test can replay the same
// rolls.
func Seed(seed int64) {
	r.Seed(seed)
}
