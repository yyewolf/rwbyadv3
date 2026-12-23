package live

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/gorilla/websocket"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// dungeonRuntime is what a dungeon room needs besides its run: the typed
// run for its end and its saves, the run row's id (uuid.Nil() for a practice
// run, which saves and finishes nothing), and whether the end screen was
// sent, after which the room is dead to new joins.
type dungeonRuntime struct {
	run   *Run
	runID uuid.UUID
	done  bool
	// saved is when the run row was last saved: a connected player who
	// makes no progress still refreshes LastSeenAt every heartbeatEvery,
	// so the abandon job never ends a run someone is playing.
	saved time.Time
}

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
// the row's seed, the saved progress restored, and every connect refreshes
// the row's LastSeenAt so the abandon job leaves live runs alone.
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

	// A connect counts as having been seen, even before anything happens.
	if err := h.store.SaveRun(r.Context(), run.ID, *runStateOf(run)); err != nil {
		h.log.Error("dungeon hub could not refresh the run", "err", err, "run", run.ID)
	}

	for {
		rm := h.getDungeonRunRoom(run, fighter)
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
	rm := &room{
		hub:     h,
		id:      id,
		game:    run,
		dungeon: &dungeonRuntime{run: run},
		clients: map[string]*client{},
		idle:    time.NewTimer(h.idle),
		ended:   make(chan struct{}),
	}
	h.rooms[id] = rm
	h.wg.Add(1)
	go rm.run()
	return rm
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
	rm := &room{
		hub:     h,
		id:      id,
		game:    r,
		dungeon: &dungeonRuntime{run: r, runID: run.ID, saved: time.Now()},
		clients: map[string]*client{},
		idle:    time.NewTimer(h.idle),
		ended:   make(chan struct{}),
	}
	h.rooms[id] = rm
	h.wg.Add(1)
	go rm.run()
	return rm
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

// endDungeon sends the run's end screen once and closes the room with 4011
// after EndScreen. The room's own stop path never runs first: the run is
// over, the room has nothing left to step. reward is what FinishRun paid
// for a real run; nil means a practice run, or a finish that failed, and
// the screen falls back to what the run's state holds.
func (rm *room) endDungeon(won bool, reward *dungeons.Reward) {
	msg := rm.dungeonEndMessage(won, reward)

	rm.mu.Lock()
	if rm.dungeon.done {
		rm.mu.Unlock()
		return
	}
	rm.dungeon.done = true
	rm.endMsg = msg
	for _, c := range rm.clients {
		c.push(msg)
	}
	rm.mu.Unlock()

	go func() {
		timer := time.NewTimer(rm.hub.endScreen)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-rm.hub.stopping:
			return
		}
		rm.stop(closeRunOver, "run_over")
		close(rm.ended)
	}()
}

// dungeonEndMessage renders the dungeon's end screen: the outcome and the
// loot kept. A real run shows what its payout paid; a practice run has
// nothing banked yet, so its totals are what the run's state has taken.
// Boxes are keyed by their kind without the box: prefix, the shape the
// payout reports too. A lost run keeps no Dust: dust is 0 there and
// dustLost reports the crystal it took and then lost, so the screen can
// say so.
func (rm *room) dungeonEndMessage(won bool, reward *dungeons.Reward) []byte {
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
		for _, pk := range rm.dungeon.run.State().Taken {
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
		for _, pk := range rm.dungeon.run.State().Taken {
			if pk.Kind == kindDust {
				dustLost += pk.Amount
			}
		}
	}
	return mustJSON(map[string]any{
		"t": "end", "mode": "dungeon", "won": won,
		"liens": liens, "boxes": boxes, "dust": dust, "dustLost": dustLost,
		"practice": reward == nil,
	})
}
