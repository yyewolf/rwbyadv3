package live

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"uuid"
)

// duelRoom relays one turn-based fight, a duel or a solo Grimm fight, to
// its fighters and spectators. It has no
// simulation and no tick: the engine owns the duel, the room polls its
// version every DuelPoll and, when it moved, sends every client the new
// turn and their own view of the state. A fighter's pick goes straight to
// the engine and is followed by an immediate poll.
type duelRoom struct {
	hub    *Hub
	id     string
	duelID uuid.UUID
	src    DuelSource

	// pollMu serialises polls: the source is queried without mu held, so
	// two polls must not interleave their reads and sends.
	pollMu sync.Mutex

	// dead is read without mu so the hub can check it under its own lock.
	dead atomic.Bool

	mu      sync.Mutex
	clients map[string]*client // by player id
	sides   map[string]int     // by player id: 0 or 1 for a fighter, -1 for a spectator
	seen    map[*client]int    // by client: the highest turn number it was sent; -1 before turn 1
	idle    *time.Timer        // fires when the room has been empty long enough

	// delivered is the duel version each client last received a full
	// render of. A client behind the duel's current version is rendered
	// again on the next poll, so a failed render is retried, and a joiner
	// that rendered before a poll moved on is caught up.
	delivered map[*client]string
	gotEnd    map[*client]bool // by client: the end screen was sent to it
	ended     bool             // the end screen was sent; the close follows
	over      chan struct{}
}

// sourceTimeout bounds every call the room makes to the duel source, so a
// hung database stalls one poll, not the room.
const sourceTimeout = 5 * time.Second

func sourceCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), sourceTimeout)
}

// duelPick is what a fighter's client sends to play its move.
type duelPick struct {
	T string `json:"t"`
	C string `json:"c"`
}

func (rm *duelRoom) isDead() bool { return rm.dead.Load() }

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
			empty := len(rm.clients) == 0 && !rm.isDead()
			if empty {
				rm.dead.Store(true)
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
// is gone and the room has closed. The source is queried without the room's
// lock held.
func (rm *duelRoom) poll() bool {
	rm.pollMu.Lock()
	defer rm.pollMu.Unlock()

	rm.mu.Lock()
	if rm.isDead() {
		rm.mu.Unlock()
		return false
	}
	// Once the duel ended the poll still runs: a client that joined late
	// or failed a render is behind and must get the end screen.
	rm.mu.Unlock()

	ctx, cancel := sourceCtx()
	v, err := rm.src.Version(ctx, rm.duelID)
	cancel()
	if err != nil {
		if errors.Is(err, ErrNoDuel) {
			rm.stop(closeNoDuel, "no_duel")
			return false
		}
		rm.hub.log.Error("duel hub could not read the duel's version", "err", err, "duel", rm.duelID)
		return true
	}

	clients, watching := rm.snapshot()
	type view struct {
		c                *client
		state, turn, end []byte
	}
	views := make([]view, 0, len(clients))
	for _, c := range clients {
		rm.mu.Lock()
		current := rm.delivered[c] == v
		rm.mu.Unlock()
		if current {
			continue
		}
		ctx, cancel := sourceCtx()
		state, turn, end, err := rm.src.Messages(ctx, rm.duelID, c.player, watching)
		cancel()
		if err != nil {
			// Not marked delivered: the next poll tries this client again.
			rm.hub.log.Error("duel hub could not render the duel", "err", err, "duel", rm.duelID, "player", c.player)
			continue
		}
		views = append(views, view{c, state, turn, end})
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()
	finished := false
	for _, vw := range views {
		last, ok := rm.seen[vw.c]
		if !ok {
			continue // left meanwhile
		}
		rm.delivered[vw.c] = v
		if n, ok := turnNumber(vw.turn); ok && n > last {
			vw.c.push(vw.turn)
			rm.seen[vw.c] = n
		}
		vw.c.push(vw.state)
		if vw.end != nil {
			if !rm.gotEnd[vw.c] {
				vw.c.push(vw.end)
				rm.gotEnd[vw.c] = true
			}
			finished = true
		}
	}
	if finished {
		rm.finishLocked()
	}
	return true
}

// snapshot lists the connected clients and the spectators count.
func (rm *duelRoom) snapshot() ([]*client, int) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	clients := make([]*client, 0, len(rm.clients))
	for _, c := range rm.clients {
		clients = append(clients, c)
	}
	return clients, rm.watchingLocked()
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
	if rm.isDead() {
		return false
	}
	ctx, cancel := sourceCtx()
	defer cancel()
	side, err := rm.src.Side(ctx, rm.duelID, c.player)
	if err != nil {
		rm.refuse(c, err)
		return true
	}

	// The version is read before the render: the render is at least that
	// fresh, and a poll that moved on meanwhile catches the joiner up.
	version, err := rm.src.Version(ctx, rm.duelID)
	if err != nil {
		rm.refuse(c, err)
		return true
	}

	// The count the client sees includes itself, and not its predecessor.
	rm.mu.Lock()
	watching := 0
	if side < 0 {
		watching = 1
	}
	for player, o := range rm.sides {
		if o < 0 && player != c.player {
			watching++
		}
	}
	rm.mu.Unlock()
	state, turn, end, err := rm.src.Messages(ctx, rm.duelID, c.player, watching)
	if err != nil {
		rm.refuse(c, err)
		return true
	}

	rm.mu.Lock()
	if rm.isDead() {
		rm.mu.Unlock()
		return false
	}
	old := rm.clients[c.player]
	if old != nil {
		delete(rm.seen, old)
		delete(rm.delivered, old)
		delete(rm.gotEnd, old)
	}
	rm.clients[c.player] = c
	rm.sides[c.player] = side
	// The joiner is up to date as of its own state: only its own turn
	// bookkeeping moves, so the others still get a turn they have not seen.
	rm.seen[c] = -1
	rm.delivered[c] = version
	if n, ok := turnNumber(turn); ok {
		rm.seen[c] = n
	}
	// The greeting goes into the client's buffer before the room can send it
	// anything else, so the client always reads welcome first.
	c.push(mustJSON(map[string]any{"t": "welcome", "v": 1, "mode": "duel", "id": c.player, "side": side}))
	c.push(state)
	if end != nil {
		c.push(end)
		rm.gotEnd[c] = true
		rm.finishLocked()
	}
	rm.idle.Stop()
	rm.mu.Unlock()

	// A new spectator changes the watching count the others see.
	if old == nil && side < 0 {
		rm.refreshOthers(c)
	}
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

// refreshOthers sends everyone but except a fresh state: the spectators
// count changed.
func (rm *duelRoom) refreshOthers(except *client) {
	clients, watching := rm.snapshot()
	for _, o := range clients {
		if o == except {
			continue
		}
		ctx, cancel := sourceCtx()
		state, _, _, err := rm.src.Messages(ctx, rm.duelID, o.player, watching)
		cancel()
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
		if rm.clients[c.player] != c {
			// A newer connection of the same player already replaced this
			// one: the room's membership is theirs.
			rm.mu.Unlock()
			return
		}
		side := rm.sides[c.player]
		delete(rm.clients, c.player)
		delete(rm.sides, c.player)
		delete(rm.seen, c)
		delete(rm.delivered, c)
		delete(rm.gotEnd, c)
		if len(rm.clients) == 0 {
			rm.idle.Reset(rm.hub.idle)
		}
		rm.mu.Unlock()
		if side < 0 {
			rm.refreshOthers(nil)
		}
	})
}

// input applies the client's messages: a fighter's pick, or a Grimm
// fighter's flee. Spectators and garbage are ignored; a refused action
// tells the sender why.
func (rm *duelRoom) input(c *client, data []byte) {
	var in duelPick
	if json.Unmarshal(data, &in) != nil {
		return
	}
	switch in.T {
	case "pick":
		rm.pick(c, in.C)
	case "flee":
		rm.flee(c)
	}
}

// pick plays a fighter's move and polls, so the resolution follows at once.
func (rm *duelRoom) pick(c *client, choice string) {
	rm.mu.Lock()
	side, ok := rm.sides[c.player]
	rm.mu.Unlock()
	if !ok || side < 0 {
		return
	}

	ctx, cancel := sourceCtx()
	err := rm.src.Pick(ctx, rm.duelID, c.player, choice)
	cancel()
	if err != nil {
		c.push(mustJSON(map[string]any{"t": "err", "m": err.Error()}))
		return
	}
	// A false poll means the room closed itself: nothing left to tell.
	_ = rm.poll()
}

// flee ends a Grimm fight as fled and polls, so the end screen follows.
// Only the fight's player may flee, and only a Grimm room knows the
// message at all: in a duel room it is ignored.
func (rm *duelRoom) flee(c *client) {
	gs, ok := rm.src.(GrimmSource)
	if !ok {
		return
	}
	rm.mu.Lock()
	side, ok := rm.sides[c.player]
	rm.mu.Unlock()
	if !ok || side != 0 {
		return
	}

	ctx, cancel := sourceCtx()
	err := gs.Flee(ctx, rm.duelID, c.player)
	cancel()
	if err != nil {
		c.push(mustJSON(map[string]any{"t": "err", "m": err.Error()}))
		return
	}
	_ = rm.poll()
}

// stop closes every client and marks the room dead.
func (rm *duelRoom) stop(code int, reason string) {
	rm.dead.Store(true)
	rm.mu.Lock()
	clients := make([]*client, 0, len(rm.clients))
	for _, c := range rm.clients {
		clients = append(clients, c)
	}
	rm.clients = map[string]*client{}
	rm.sides = map[string]int{}
	rm.seen = map[*client]int{}
	rm.delivered = map[*client]string{}
	rm.gotEnd = map[*client]bool{}
	rm.mu.Unlock()

	for _, c := range clients {
		c.closeWith(code, reason)
	}
}
