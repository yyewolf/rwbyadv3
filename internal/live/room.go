package live

import (
	"context"
	"encoding/json"
	"sync"
	"time"
	"uuid"

	"github.com/gorilla/websocket"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
)

// clientRoom is what a client's reader and writer need from the room they
// belong to: arena, dungeon and practice rooms and duel rooms all are one.
type clientRoom interface {
	leave(c *client)
	input(c *client, data []byte)
}

// game is one room's simulation, the part the hub's generic paths need.
// The arena's Fight and the dungeon's Run both implement it: the hub steps
// either at 20 Hz and relays its snapshots without knowing which mode runs.
type game interface {
	Join(Fighter) (int, bool)
	Leave(playerID string)
	Input(playerID string, in Input)
	Step(dt float64)
	Snapshot(viewer string) []byte
	Welcome(viewer string) []byte
	Roster() []byte
}

// room is one fight and its connected clients. The fight is only touched
// under the room's mutex, which the room goroutine's tick, the clients'
// readers and the join/leave paths all take. Arena rooms carry an
// arenaRuntime, a typed fight for their flushes and flush their damage to
// the row; practice rooms are nil there and never flush. Dungeon rooms
// carry a dungeonRuntime and a typed run for their end, and no fight.
type room struct {
	hub  *Hub
	id   string
	game game

	// fight is set only for arena and practice rooms, for the flush paths.
	fight *Fight

	// arena is set only for arena rooms.
	arena  *arenaRuntime
	flush  *time.Ticker
	ended  chan struct{} // closed when the end screen is over; nil for practice
	endMsg []byte        // the end screen, replayed to clients joining mid-screen

	// dungeon is set only for dungeon rooms.
	dungeon *dungeonRuntime

	mu      sync.Mutex
	clients map[string]*client // by player id
	dead    bool
	idle    *time.Timer // fires when the room has been empty long enough
}

func (rm *room) isDead() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.dead || (rm.arena != nil && rm.arena.done) || (rm.dungeon != nil && rm.dungeon.done)
}

// run steps the fight at 20 Hz and sends every client a snapshot of the
// fight as their own player sees it. Arena rooms also flush their damage
// to the row and hold the end screen before closing. It returns when the
// room idles out, the hub stops or the arena's end screen is over, and
// unregisters itself either way.
func (rm *room) run() {
	defer rm.hub.forget(rm)

	ticker := time.NewTicker(time.Second / tickRate)
	defer ticker.Stop()
	stats := time.NewTicker(statsEvery)
	defer stats.Stop()
	if rm.flush != nil {
		defer rm.flush.Stop()
	}

	// A nil channel never fires: practice rooms have no flush tick and no
	// end screen.
	var flushC <-chan time.Time
	if rm.flush != nil {
		flushC = rm.flush.C
	}
	var endedC <-chan struct{}
	if rm.ended != nil {
		endedC = rm.ended
	}

	var bytes, ticks int
	for {
		select {
		case <-rm.idle.C:
			rm.mu.Lock()
			empty := len(rm.clients) == 0 && !rm.dead
			if empty {
				rm.dead = true
			}
			rm.mu.Unlock()
			if empty {
				return
			}
			// A client arrived between the timer firing and this check:
			// keep going; the next empty leave re-arms the timer.

		case <-rm.hub.stopping:
			rm.stop(websocket.CloseGoingAway, "server stopping")
			return

		case <-endedC:
			if rm.dungeon != nil {
				rm.stop(closeRunOver, "run_over")
			} else {
				rm.stop(closeArenaOver, "arena_over")
			}
			return

		case <-flushC:
			rm.flushArena()

		case <-ticker.C:
			rm.mu.Lock()
			rm.game.Step(1.0 / tickRate)
			for _, c := range rm.clients {
				snap := rm.game.Snapshot(c.player)
				bytes += len(snap)
				ticks++
				select {
				case c.out <- snap:
				default: // a slow client drops snapshots rather than stalling the loop
				}
			}
			// An arena room flushes the moment its pool looks empty and it
			// holds unflushed damage, so the win lands within a tick of
			// the last hit. When the fight's own clock runs out the room
			// ends too: one last flush persists what the row still
			// accepts, and the store's verdict — or the escape it has not
			// recorded yet — becomes the end screen.
			mustFlush := rm.arena != nil && !rm.arena.done && (rm.fight.Over() || (rm.fight.PoolEmpty() && rm.fight.hasPendingDamage()))
			// A dungeon room whose run just ended holds its end screen
			// once; won is read under the lock, the run cannot change it
			// again. A real run also saves its progress the moment it
			// changed — the flag and the state are read under the lock,
			// the store call happens outside it.
			var runOver *bool
			if rm.dungeon != nil && !rm.dungeon.done && rm.dungeon.run.Over() {
				won := rm.dungeon.run.Won()
				runOver = &won
			}
			var saveRun *RunState
			if rm.dungeon != nil && rm.dungeon.runID != uuid.Nil() && !rm.dungeon.done {
				changed := rm.dungeon.run.TakeChanged()
				heartbeat := len(rm.clients) > 0 && time.Since(rm.dungeon.saved) >= heartbeatEvery
				if changed || heartbeat {
					st := rm.dungeon.run.State()
					saveRun = &st
					rm.dungeon.saved = time.Now()
				}
			}
			rm.mu.Unlock()
			// The flush takes the room's lock itself: never call it with
			// the lock held.
			if mustFlush {
				rm.flushArena()
				rm.mu.Lock()
				over := !rm.arena.done && rm.fight.Over()
				rm.mu.Unlock()
				if over {
					rm.endArena(nil)
				}
			}
			if saveRun != nil {
				if err := rm.hub.store.SaveRun(context.Background(), rm.dungeon.runID, *saveRun); err != nil {
					rm.hub.log.Error("dungeon save failed", "err", err, "run", rm.dungeon.runID)
				}
			}
			if runOver != nil {
				var reward *dungeons.Reward
				if rm.dungeon.runID != uuid.Nil() {
					r, err := rm.hub.store.FinishRun(context.Background(), rm.dungeon.runID, *runOver)
					if err != nil {
						rm.hub.log.Error("dungeon finish failed", "err", err, "run", rm.dungeon.runID)
					}
					reward = r
				}
				rm.endDungeon(*runOver, reward)
			}

		case <-stats.C:
			rm.mu.Lock()
			players := len(rm.clients)
			perTick := 0
			if ticks > 0 {
				perTick = bytes / ticks
			}
			rm.mu.Unlock()
			rm.hub.log.Info("room", "room", rm.id, "players", players, "bytes_per_tick", perTick)
			bytes, ticks = 0, 0
		}
	}
}

// addClient joins the fight with the given fighter and starts the client's
// reader and writer. The same player's older connection, if any, is closed
// with 4001 and keeps no room in the fight: the newer socket takes over.
func (rm *room) addClient(c *client, fighter Fighter) bool {
	rm.mu.Lock()
	if rm.dead {
		rm.mu.Unlock()
		return false
	}

	old := rm.clients[c.player]
	// The simulation keys players by PlayerID, so a replacing connection
	// keeps the player's health, cooldowns and damage.
	rm.game.Join(fighter)
	// The greeting goes into the client's buffer before the room's tick
	// can see it, so the client always reads welcome first.
	c.push(rm.game.Welcome(c.player))
	roster := rm.game.Roster()
	c.push(roster)
	// A client joining during the end screen missed the end message: give
	// it the same screen before its close.
	if rm.endMsg != nil {
		c.push(rm.endMsg)
	}
	rm.clients[c.player] = c
	rm.idle.Stop()
	var others []*client
	for _, o := range rm.clients {
		if o != c {
			others = append(others, o)
		}
	}
	rm.mu.Unlock()

	// A body the others have not seen appeared in the fight: tell them. A
	// replacing connection changes nothing about the roster.
	if old == nil {
		for _, o := range others {
			o.push(roster)
		}
	}
	if old != nil {
		old.closeWith(closeReplaced, "replaced")
	}

	go c.read(rm)
	go c.write(rm)
	return true
}

// input applies the client's message to the fight, under the room's mutex.
func (rm *room) input(c *client, data []byte) {
	var in Input
	if json.Unmarshal(data, &in) != nil {
		return // garbage input: ignored, like the prototype's server
	}
	rm.mu.Lock()
	rm.game.Input(c.player, in)
	rm.mu.Unlock()
}

// leave removes the client: from the room, then their body from the fight
// (their damage and cooldowns are kept for a rejoin). It is idempotent and
// safe for the reader, the writer and a replacement to all reach it.
func (rm *room) leave(c *client) {
	c.once.Do(func() {
		c.conn.Close()
		close(c.done)

		rm.mu.Lock()
		if rm.clients[c.player] != c {
			// A newer connection of the same player already replaced this
			// one: the fight's membership is theirs.
			rm.mu.Unlock()
			return
		}
		delete(rm.clients, c.player)
		last := len(rm.clients) == 0
		if last {
			rm.idle.Reset(rm.hub.idle)
		}
		rm.game.Leave(c.player)
		roster := rm.game.Roster()
		var others []*client
		for _, o := range rm.clients {
			others = append(others, o)
		}
		rm.mu.Unlock()

		for _, o := range others {
			o.push(roster)
		}
	})
}

// stop closes every client and marks the room dead; the run loop is about
// to return.
func (rm *room) stop(code int, reason string) {
	rm.mu.Lock()
	rm.dead = true
	clients := make([]*client, 0, len(rm.clients))
	for _, c := range rm.clients {
		clients = append(clients, c)
	}
	rm.clients = map[string]*client{}
	rm.mu.Unlock()

	for _, c := range clients {
		c.closeWith(code, reason)
	}
}
