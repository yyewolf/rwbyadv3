package live

import (
	"math/rand"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
)

// getRoom returns the practice room's fight, starting it on the first
// connection. A dead room is replaced; nil means the hub is stopped.
func (h *Hub) getRoom(id string) *room {
	id = "practice:" + id
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil
	}
	if rm := h.rooms[id]; rm != nil && !rm.isDead() {
		return rm
	}

	seed := time.Now().UnixNano()
	f := NewFight(practiceBoss(rand.New(rand.NewSource(seed))), Options{Seed: seed, Practice: true})
	rm := &room{
		hub:     h,
		id:      id,
		game:    f,
		fight:   f,
		clients: map[string]*client{},
		idle:    time.NewTimer(h.idle),
	}
	h.rooms[id] = rm
	h.wg.Add(1)
	go rm.run()
	return rm
}

// practiceBoss draws a practice room's opponent: a random Grimm card with
// attacks, at the arenas' boss level with the practice IV and rarity.
func practiceBoss(rng *rand.Rand) Fighter {
	return Fighter{
		PlayerID: "boss",
		Name:     "Practice Grimm",
		Card:     randomGrimm(rng),
		Level:    arenas.BossLevel,
		IV:       practiceIV,
		Rarity:   practiceRarity,
	}
}
