package live

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/gorilla/websocket"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// dungeonMode saves a run's progress to its row and pays it out at its end. A
// practice run has no row (id is uuid.Nil()): it saves and pays nothing.
type dungeonMode struct {
	run *Run
	id  uuid.UUID
	// saved is when the row was last saved: a connected player who makes no
	// progress still refreshes LastSeenAt every heartbeatEvery, so the
	// abandon job never ends a run someone is playing.
	saved  time.Time
	failed bool // the last save did not go through: wait before the next
	busy   bool // a save is under way
}

// saveRetry is how long a failed save waits before the next.
const saveRetry = 2 * time.Second

// serveDungeonPractice joins the player's dungeon-practice room: one run
// over a freshly generated floor, theirs alone, nothing persisted. A room
// whose end screen is over is replaced by a fresh run on the next join.
func (h *Hub) serveDungeonPractice(c *client, fighter Fighter) {
	for {
		rm := h.getDungeonRoom(c.player, fighter)
		if rm == nil {
			c.closeWith(websocket.CloseGoingAway, "server stopping")
			return
		}
		if rm.addClient(c, fighter) {
			return
		}
		// The room idled out while joining: it is already replaced by a
		// fresh one, join that instead.
	}
}

// serveDungeonRun joins the player's real run: the floor is rebuilt from
// the row's seed and the saved progress restored.
func (h *Hub) serveDungeonRun(c *client, r *http.Request, playerID string) {
	run, err := h.store.ActiveRun(r.Context(), playerID)
	if err != nil {
		h.log.Error("dungeon hub could not read the active run", "err", err, "player", playerID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	if run == nil {
		c.closeWith(closeNoRun, "no_run")
		return
	}

	fighter, err := h.store.RunFighter(r.Context(), run)
	if err != nil {
		if errors.Is(err, ErrNoSelectedCard) {
			c.closeWith(closeNoCard, "no_card")
			return
		}
		h.log.Error("dungeon hub could not load the run's fighter", "err", err, "run", run.ID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	c.player = playerID

	for {
		rm := h.getDungeonRunRoom(run, fighter)
		if rm == nil {
			c.closeWith(websocket.CloseGoingAway, "server stopping")
			return
		}
		if rm.addClient(c, fighter) {
			// A connect counts as having been seen. The room saves it, not
			// this row, which may be older than what the room holds.
			rm.mu.Lock()
			rm.mode.(*dungeonMode).saved = time.Time{}
			rm.mu.Unlock()
			return
		}
		// The room idled out while joining: it is already replaced by a
		// fresh one, join that instead.
	}
}

// getDungeonRoom returns the player's practice run, generating a fresh
// floor on the first connection. A dead room is replaced; nil means the
// hub is stopped.
func (h *Hub) getDungeonRoom(playerID string, fighter Fighter) *room {
	id := "dungeon-practice:" + playerID
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil
	}
	if rm := h.rooms[id]; rm != nil && !rm.isDead() {
		return rm
	}

	// Practice builds a current-version floor, so it shows the new rooms
	// without a run row to version it.
	run := NewRun(fighter, dungeons.GenerateVersion(time.Now().UnixNano(), dungeons.FloorVersion), nil)
	return h.startRoom(id, run, &dungeonMode{run: run})
}

// getDungeonRunRoom returns the real run's room, rebuilding the floor from
// the row's seed and floor version with the saved progress on the first
// connection. A dead room is replaced; nil means the hub is stopped.
func (h *Hub) getDungeonRunRoom(run *models.Dungeon, fighter Fighter) *room {
	id := "dungeon:" + run.ID.String()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil
	}
	if rm := h.rooms[id]; rm != nil && !rm.isDead() {
		return rm
	}

	r := NewRun(fighter, dungeons.GenerateVersion(run.Seed, run.FloorVersion), runStateOf(run))
	return h.startRoom(id, r, &dungeonMode{run: r, id: run.ID})
}

// runStateOf renders a run row's saved progress as the run's state, for
// rebuilding the floor or refreshing the row.
func runStateOf(row *models.Dungeon) *RunState {
	return &RunState{
		Room:    row.Room,
		Cleared: row.Cleared.V,
		HP:      row.HP,
		Opened:  row.Opened.V,
		Taken:   row.Taken.V,
	}
}

// afterTick saves the run the moment its progress changed and on a heartbeat,
// and pays it out once it is over. One save runs at a time; what changes
// meanwhile goes with the next.
func (m *dungeonMode) afterTick(rm *room) {
	if m.busy || rm.endMsg != nil {
		return
	}
	over, won := m.run.Over(), m.run.Won()
	if m.id == uuid.Nil() {
		if over {
			rm.finish(m.endMessage(won, nil), closeRunOver, "run_over")
		}
		return
	}
	since := time.Since(m.saved)
	if m.failed && !over && since < saveRetry {
		return
	}
	changed := m.run.TakeChanged()
	heartbeat := len(rm.clients) > 0 && since >= heartbeatEvery
	if !over && !changed && !heartbeat {
		return
	}
	m.busy, m.saved = true, time.Now()
	st := m.run.State()
	if over {
		rm.work.Go(func() { m.finish(rm, st, changed, won) })
	} else {
		rm.work.Go(func() { m.save(rm, st) })
	}
}

// save stores the run's progress; a failed one marks it changed again.
func (m *dungeonMode) save(rm *room, st RunState) {
	err := rm.try(func(ctx context.Context) error { return rm.hub.store.SaveRun(ctx, m.id, st) })
	rm.mu.Lock()
	defer rm.mu.Unlock()
	m.busy, m.failed = false, err != nil
	if err != nil {
		rm.hub.log.Error("dungeon save failed", "err", err, "run", m.id)
		m.run.changed = true
	}
}

// finish pays the run out and puts its end screen up. The payout reads the row,
// so the last progress goes in first. Should the store stay down, a won run is
// paid on the next connect: its row remembers the boss room as cleared.
func (m *dungeonMode) finish(rm *room, st RunState, changed, won bool) {
	var err error
	if changed {
		err = rm.retry("dungeon save", func(ctx context.Context) error { return rm.hub.store.SaveRun(ctx, m.id, st) })
	}
	var reward *dungeons.Reward
	if err == nil {
		err = rm.retry("dungeon finish", func(ctx context.Context) error {
			r, err := rm.hub.store.FinishRun(ctx, m.id, won)
			if r != nil {
				// Paid; only the announcement is missing, and a second
				// try would find the run ended.
				reward = r
				if err != nil {
					rm.hub.log.Error("dungeon result not announced", "err", err, "run", m.id)
				}
				return nil
			}
			return err
		})
	}
	if err != nil {
		rm.hub.log.Error("dungeon finish failed", "err", err, "run", m.id)
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.finish(m.endMessage(won, reward), closeRunOver, "run_over")
}

// close saves progress the loop had no time to.
func (m *dungeonMode) close(rm *room) {
	rm.mu.Lock()
	pending := m.id != uuid.Nil() && rm.endMsg == nil && m.run.TakeChanged()
	st := m.run.State()
	rm.mu.Unlock()
	if !pending {
		return
	}
	if err := rm.try(func(ctx context.Context) error { return rm.hub.store.SaveRun(ctx, m.id, st) }); err != nil {
		rm.hub.log.Error("dungeon save failed", "err", err, "run", m.id)
	}
}

// endMessage renders the dungeon's end screen: the outcome and the
// loot kept. A real run shows what its payout paid; a practice run has
// nothing banked yet, so its totals are what the run's state has taken.
// Boxes are keyed by their kind without the box: prefix, the shape the
// payout reports too. A lost run keeps no Dust: dust is 0 there and
// dustLost reports the crystal it took and then lost, so the screen can
// say so.
func (m *dungeonMode) endMessage(won bool, reward *dungeons.Reward) []byte {
	liens := 0
	dust := 0
	dustLost := 0
	boxes := map[string]int{}
	if reward != nil {
		liens = int(reward.Liens)
		dust = int(reward.Dust)
		for kind, n := range reward.Boxes {
			if n > 0 {
				boxes[string(kind)] += n
			}
		}
	} else {
		for _, pk := range m.run.State().Taken {
			switch {
			case pk.Kind == "liens":
				liens += pk.Amount
			case pk.Kind == kindDust:
				dust += pk.Amount
			case strings.HasPrefix(pk.Kind, "box:"):
				boxes[strings.TrimPrefix(pk.Kind, "box:")] += pk.Amount
			}
		}
	}
	if !won {
		dust = 0
		for _, pk := range m.run.State().Taken {
			if pk.Kind == kindDust {
				dustLost += pk.Amount
			}
		}
	}
	return mustJSON(map[string]any{
		"t": "end", "mode": "dungeon", "won": won,
		"liens": liens, "boxes": boxes, "dust": dust, "dustLost": dustLost,
		"practice": m.id == uuid.Nil(),
	})
}
