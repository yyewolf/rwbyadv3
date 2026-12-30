package live

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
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
	Keep() bool // the snapshot must arrive, see World.Keep
	Welcome(viewer string) []byte
	Roster() []byte
}

// roomMode is what a mode keeps outside its simulation: the row it saves to
// and how its fight ends. A practice arena has none.
type roomMode interface {
	// afterTick runs after every step, under the room's mutex. It never
	// blocks: what talks to the store goes through room.work.
	afterTick(rm *room)
	// close saves what is left once the loop has ended and its work is done.
	close(rm *room)
}

// room is one fight and its connected clients. The fight is only touched
// under the room's mutex, which the room goroutine's tick, the clients'
// readers, the join and leave paths and the store work all take.
type room struct {
	hub  *Hub
	id   string
	game game
	mode roomMode // nil for a practice arena

	work sync.WaitGroup // store calls under way

	mu      sync.Mutex
	clients map[string]*client // by player id
	stepped time.Time          // when the last step ran
	dead    bool
	idle    *time.Timer // fires when the room has been empty long enough

	// The end screen: set once by finish, replayed to clients joining
	// mid-screen, and followed by this close code.
	endMsg    []byte
	endCode   int
	endReason string
	ended     chan struct{} // closed when the end screen is over
}

// startRoom registers a room and starts its loop. The hub's mutex is held.
func (h *Hub) startRoom(id string, g game, mode roomMode) *room {
	rm := &room{
		hub:     h,
		id:      id,
		game:    g,
		mode:    mode,
		clients: map[string]*client{},
		stepped: time.Now(),
		idle:    time.NewTimer(h.idle),
		ended:   make(chan struct{}),
	}
	h.rooms[id] = rm
	h.wg.Add(1)
	go rm.run()
	return rm
}

func (rm *room) isDead() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.dead || rm.endMsg != nil
}

// run steps the fight at 20 Hz and sends every client a snapshot of the
// fight as their own player sees it. It returns when the room idles out, the
// hub stops or the end screen is over, saves what is left and unregisters
// itself either way.
func (rm *room) run() {
	defer rm.hub.forget(rm)
	defer func() {
		rm.work.Wait()
		if rm.mode != nil {
			rm.mode.close(rm)
		}
	}()

	ticker := time.NewTicker(time.Second / tickRate)
	defer ticker.Stop()
	stats := time.NewTicker(statsEvery)
	defer stats.Stop()

	var bytes, sent int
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

		case <-rm.ended:
			rm.stop(rm.endCode, rm.endReason)
			return

		case <-ticker.C:
			rm.mu.Lock()
			rm.game.Step(1.0 / tickRate)
			rm.stepped = time.Now()
			keep := rm.game.Keep()
			for _, c := range rm.clients {
				snap := rm.game.Snapshot(c.player)
				bytes += len(snap)
				sent++
				c.pushSnapshot(snap, keep)
			}
			if rm.mode != nil {
				rm.mode.afterTick(rm)
			}
			rm.mu.Unlock()

		case <-stats.C:
			rm.mu.Lock()
			players := len(rm.clients)
			rm.mu.Unlock()
			perTick := 0
			if sent > 0 {
				perTick = bytes / sent
			}
			rm.hub.log.Info("room", "room", rm.id, "players", players, "bytes_per_tick", perTick)
			bytes, sent = 0, 0
		}
	}
}

// try makes one store call, bounded in time.
func (rm *room) try(call func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	return call(ctx)
}

// retry repeats a store call that must not be lost until it goes through, the
// tries run out or the hub stops.
func (rm *room) retry(what string, call func(context.Context) error) error {
	err := rm.try(call)
	for _, wait := range storeRetries {
		if err == nil {
			return nil
		}
		rm.hub.log.Error(what+" failed, trying again", "err", err, "room", rm.id, "wait", wait)
		select {
		case <-time.After(wait):
		case <-rm.hub.stopping:
			return err
		}
		err = rm.try(call)
	}
	return err
}

// finish puts the end screen up, once: every client gets the message, and the
// close code follows after EndScreen. The room's mutex is held.
func (rm *room) finish(msg []byte, code int, reason string) {
	if rm.endMsg != nil {
		return
	}
	rm.endMsg, rm.endCode, rm.endReason = msg, code, reason
	for _, c := range rm.clients {
		c.push(msg)
	}
	time.AfterFunc(rm.hub.endScreen, func() { close(rm.ended) })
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
	in.At = max(0, min(1.0/tickRate, time.Since(rm.stepped).Seconds()))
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
