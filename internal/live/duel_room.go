package live

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"uuid"
)

// duelRoom relays one duel to its fighters and spectators. It has no
// simulation and no tick: the engine owns the duel, the room polls its
// version every DuelPoll and, when it moved, sends every client the new
// turn and their own view of the state. A fighter's pick goes straight to
// the engine and is followed by an immediate poll.
type duelRoom struct {
	hub    *Hub
	id     string
	duelID uuid.UUID
	src    DuelSource

	mu      sync.Mutex
	clients map[string]*client // by player id
	sides   map[string]int     // by player id: 0 or 1 for a fighter, -1 for a spectator
	dead    bool
	idle    *time.Timer // fires when the room has been empty long enough

	version  string // the duel's last seen fingerprint
	lastTurn int    // the highest turn number sent; -1 before turn 1
	ended    bool   // the end screen was sent; the close follows
	over     chan struct{}
}

// duelPick is what a fighter's client sends to play its move.
type duelPick struct {
	T string `json:"t"`
	C string `json:"c"`
}

func (rm *duelRoom) isDead() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.dead
}

// run polls the duel until the room idles out, the hub stops or the end
// screen is over, and unregisters itself either way.
func (rm *duelRoom) run() {
	defer rm.hub.forgetDuel(rm)

	poll := time.NewTicker(rm.hub.duelPoll)
	defer poll.Stop()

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

		case <-rm.over:
			rm.stop(closeDuelOver, "duel_over")
			return

		case <-poll.C:
			if !rm.poll() {
				return
			}
		}
	}
}

// poll looks at the duel's version and, when it moved, sends every client
// the new turn (once) and their own state. It reports false when the duel
// is gone and the room has closed.
func (rm *duelRoom) poll() bool {
	rm.mu.Lock()
	if rm.dead {
		rm.mu.Unlock()
		return false
	}
	if rm.ended {
		rm.mu.Unlock()
		return true
	}
	v, err := rm.src.Version(context.Background(), rm.duelID)
	if err != nil {
		rm.mu.Unlock()
		if errors.Is(err, ErrNoDuel) {
			rm.stop(closeNoDuel, "no_duel")
			return false
		}
		rm.hub.log.Error("duel hub could not read the duel's version", "err", err, "duel", rm.duelID)
		return true
	}
	if v == rm.version {
		rm.mu.Unlock()
		return true
	}
	rm.version = v
	rm.broadcastLocked()
	rm.mu.Unlock()
	return true
}

// broadcastLocked sends every client the turn, if it is new, then their own
// state, then the end screen once the duel is over. The room's lock is held.
func (rm *duelRoom) broadcastLocked() {
	watching := rm.watchingLocked()
	turnN := rm.lastTurn
	var end []byte
	for player, c := range rm.clients {
		state, turn, e, err := rm.src.Messages(context.Background(), rm.duelID, player, watching)
		if err != nil {
			rm.hub.log.Error("duel hub could not render the duel", "err", err, "duel", rm.duelID, "player", player)
			continue
		}
		if n, ok := turnNumber(turn); ok && n > rm.lastTurn {
			c.push(turn)
			turnN = max(turnN, n)
		}
		c.push(state)
		if e != nil {
			c.push(e)
			end = e
		}
	}
	rm.lastTurn = turnN
	if end != nil {
		rm.finishLocked()
	}
}

// finishLocked starts the end screen's countdown, once: the room closes its
// clients with 4014 when it is over.
func (rm *duelRoom) finishLocked() {
	if rm.ended {
		return
	}
	rm.ended = true
	go func() {
		timer := time.NewTimer(rm.hub.endScreen)
		defer timer.Stop()
		select {
		case <-timer.C:
			close(rm.over)
		case <-rm.hub.stopping:
		}
	}()
}

// watchingLocked counts the connected spectators.
func (rm *duelRoom) watchingLocked() int {
	n := 0
	for _, side := range rm.sides {
		if side < 0 {
			n++
		}
	}
	return n
}

// turnNumber reads the "n" of a turn message.
func turnNumber(turn []byte) (int, bool) {
	if turn == nil {
		return 0, false
	}
	var t struct {
		N int `json:"n"`
	}
	if json.Unmarshal(turn, &t) != nil {
		return 0, false
	}
	return t.N, true
}

// addClient greets the client with its welcome and state (and the end screen
// when the duel is over), then starts its reader and writer. The same
// player's older connection, if any, is closed with 4001. It reports false
// only when the room is dead and the caller should join a fresh one.
func (rm *duelRoom) addClient(c *client) bool {
	ctx := context.Background()
	side, err := rm.src.Side(ctx, rm.duelID, c.player)
	if err != nil {
		rm.refuse(c, err)
		return true
	}

	rm.mu.Lock()
	if rm.dead {
		rm.mu.Unlock()
		return false
	}
	// The count the client sees includes itself, and not its predecessor.
	watching := 0
	if side < 0 {
		watching = 1
	}
	for player, o := range rm.sides {
		if o < 0 && player != c.player {
			watching++
		}
	}
	state, turn, end, err := rm.src.Messages(ctx, rm.duelID, c.player, watching)
	if err != nil {
		rm.mu.Unlock()
		rm.refuse(c, err)
		return true
	}
	old := rm.clients[c.player]
	rm.clients[c.player] = c
	rm.sides[c.player] = side
	// The greeting goes into the client's buffer before the room can send it
	// anything else, so the client always reads welcome first.
	c.push(mustJSON(map[string]any{"t": "welcome", "v": 1, "mode": "duel", "id": c.player, "side": side}))
	c.push(state)
	if end != nil {
		c.push(end)
		rm.finishLocked()
	}
	if n, ok := turnNumber(turn); ok {
		rm.lastTurn = max(rm.lastTurn, n)
	}
	rm.idle.Stop()
	// A new spectator changes the watching count the others see.
	if old == nil && side < 0 {
		rm.otherStatesLocked(c)
	}
	rm.mu.Unlock()

	if old != nil {
		old.closeWith(closeReplaced, "replaced")
	}

	go c.read(rm)
	go c.write(rm)
	return true
}

// refuse closes a client the room could not greet.
func (rm *duelRoom) refuse(c *client, err error) {
	if errors.Is(err, ErrNoDuel) {
		c.closeWith(closeNoDuel, "no_duel")
		return
	}
	rm.hub.log.Error("duel hub could not join the duel", "err", err, "duel", rm.duelID, "player", c.player)
	c.closeWith(websocket.CloseInternalServerErr, "internal")
}

// otherStatesLocked sends everyone but except a fresh state: the spectators
// count changed.
func (rm *duelRoom) otherStatesLocked(except *client) {
	watching := rm.watchingLocked()
	for player, o := range rm.clients {
		if o == except {
			continue
		}
		state, _, _, err := rm.src.Messages(context.Background(), rm.duelID, player, watching)
		if err != nil {
			continue
		}
		o.push(state)
	}
}

// leave removes the client. It is idempotent and safe for the reader, the
// writer and a replacement to all reach it.
func (rm *duelRoom) leave(c *client) {
	c.once.Do(func() {
		c.conn.Close()
		close(c.done)

		rm.mu.Lock()
		defer rm.mu.Unlock()
		if rm.clients[c.player] != c {
			// A newer connection of the same player already replaced this
			// one: the room's membership is theirs.
			return
		}
		side := rm.sides[c.player]
		delete(rm.clients, c.player)
		delete(rm.sides, c.player)
		if len(rm.clients) == 0 {
			rm.idle.Reset(rm.hub.idle)
		}
		if side < 0 {
			rm.otherStatesLocked(nil)
		}
	})
}

// input plays a fighter's pick. Spectators and garbage are ignored; a
// refused pick tells the sender why.
func (rm *duelRoom) input(c *client, data []byte) {
	var in duelPick
	if json.Unmarshal(data, &in) != nil || in.T != "pick" {
		return
	}
	rm.mu.Lock()
	side, ok := rm.sides[c.player]
	rm.mu.Unlock()
	if !ok || side < 0 {
		return
	}

	if err := rm.src.Pick(context.Background(), rm.duelID, c.player, in.C); err != nil {
		c.push(mustJSON(map[string]any{"t": "err", "m": err.Error()}))
		return
	}
	rm.poll()
}

// stop closes every client and marks the room dead.
func (rm *duelRoom) stop(code int, reason string) {
	rm.mu.Lock()
	rm.dead = true
	clients := make([]*client, 0, len(rm.clients))
	for _, c := range rm.clients {
		clients = append(clients, c)
	}
	rm.clients = map[string]*client{}
	rm.sides = map[string]int{}
	rm.mu.Unlock()

	for _, c := range clients {
		c.closeWith(code, reason)
	}
}
