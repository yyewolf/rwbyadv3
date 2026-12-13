package live

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// The application close codes the hub sends, in the 4000–4999 range.
const (
	closeReplaced   = 4001 // the same player opened the arena elsewhere
	closeNoCard     = 4003 // the player has no selected card
	closeBadSession = 4004 // the session id is unknown or expired
)

const (
	// clientBuffer is how many messages a slow client may owe before the
	// room drops what it sends them.
	clientBuffer = 64
	writeWait    = 5 * time.Second
	// A socket is dead when nothing arrives for pongWait: the server pings
	// every pingEvery, so a healthy client answers or sends inputs.
	pongWait  = 60 * time.Second
	pingEvery = 30 * time.Second
	// statsEvery is how often a room logs its size and snapshot bytes.
	statsEvery = 30 * time.Second

	// defaultRoom hosts connections that sent no room id: one shared
	// practice room, handy for local tests.
	defaultRoom = "practice"
)

// HubOptions tune the hub. IdleStop is how long a room with nobody
// connected keeps running (its fight state included) before it is stopped.
type HubOptions struct {
	IdleStop time.Duration
	Logger   *slog.Logger
}

// Hub runs the live fights: one room per instance id, one goroutine per
// room stepping its fight at 20 Hz and sending snapshots to its clients.
type Hub struct {
	store Store
	idle  time.Duration
	log   *slog.Logger

	mu       sync.Mutex
	rooms    map[string]*room
	stopping chan struct{}
	stopped  bool
	wg       sync.WaitGroup
}

// NewHub builds a hub over the given store. Rooms stop themselves after
// IdleStop (60 s by default) with nobody connected.
func NewHub(store Store, opts HubOptions) *Hub {
	if opts.IdleStop <= 0 {
		opts.IdleStop = 60 * time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Hub{
		store:    store,
		idle:     opts.IdleStop,
		log:      opts.Logger,
		rooms:    map[string]*room{},
		stopping: make(chan struct{}),
	}
}

// Handler serves GET /apis/arena/ws?session=…&room=<instance id>. Mount it
// behind activity.RequireProxy, as web/routes.go does.
func (h *Hub) Handler() http.Handler {
	return http.HandlerFunc(h.serveWS)
}

// Stop ends every room and waits for their goroutines. Connections that
// arrive afterwards are closed; the client reconnects.
func (h *Hub) Stop() {
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		return
	}
	h.stopped = true
	h.mu.Unlock()

	close(h.stopping)
	h.wg.Wait()
}

// serveWS authenticates one websocket, then hands it to its room.
func (h *Hub) serveWS(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	conn, err := upgrader.Upgrade(rw, r, nil)
	if err != nil {
		return // the upgrader answered the handshake
	}
	c := &client{conn: conn, out: make(chan []byte, clientBuffer), done: make(chan struct{})}

	// A browser cannot set headers on a websocket: the session rides the
	// query. A web session cookie still works, like on the other routes.
	sessionID := r.URL.Query().Get("session")
	if sessionID == "" {
		sessionID = websession.SessionID(r)
	}
	playerID, err := h.store.SessionPlayer(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, ErrBadSession) {
			c.closeWith(closeBadSession, "no_session")
			return
		}
		h.log.Error("arena hub could not read the session", "err", err)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}

	fighter, err := h.store.Fighter(r.Context(), playerID)
	if err != nil {
		if errors.Is(err, ErrNoSelectedCard) {
			c.closeWith(closeNoCard, "no_card")
			return
		}
		h.log.Error("arena hub could not load the fighter", "err", err, "player", playerID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	c.player = playerID

	// The room id is the Activity instance id: everyone in the channel
	// shares one. mode is practice until the real arenas land.
	roomID := r.URL.Query().Get("room")
	if roomID == "" {
		roomID = defaultRoom
	}

	for {
		rm := h.getRoom(roomID)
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

// getRoom returns the room's fight, starting it on the first connection.
// A dead room is replaced; nil means the hub is stopped.
func (h *Hub) getRoom(id string) *room {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil
	}
	if rm := h.rooms[id]; rm != nil && !rm.isDead() {
		return rm
	}

	seed := time.Now().UnixNano()
	rm := &room{
		hub:     h,
		id:      id,
		fight:   NewFight(practiceBoss(rand.New(rand.NewSource(seed))), Options{Seed: seed, Practice: true}),
		clients: map[string]*client{},
		idle:    time.NewTimer(h.idle),
	}
	h.rooms[id] = rm
	h.wg.Add(1)
	go rm.run()
	return rm
}

func (h *Hub) forget(rm *room) {
	h.mu.Lock()
	if h.rooms[rm.id] == rm {
		delete(h.rooms, rm.id)
	}
	h.mu.Unlock()
	h.wg.Done()
}

// --- room ----------------------------------------------------------------

// room is one fight and its connected clients. The fight is only touched
// under the room's mutex, which the room goroutine's tick, the clients'
// readers and the join/leave paths all take.
type room struct {
	hub   *Hub
	id    string
	fight *Fight

	mu      sync.Mutex
	clients map[string]*client // by player id
	dead    bool
	idle    *time.Timer // fires when the room has been empty long enough
}

func (rm *room) isDead() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.dead
}

// run steps the fight at 20 Hz and sends every client a snapshot of the
// fight as their own player sees it. It returns when the room idles out or
// the hub stops, and unregisters itself either way.
func (rm *room) run() {
	defer rm.hub.forget(rm)

	ticker := time.NewTicker(time.Second / tickRate)
	defer ticker.Stop()
	stats := time.NewTicker(statsEvery)
	defer stats.Stop()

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

		case <-ticker.C:
			rm.mu.Lock()
			rm.fight.Step(1.0 / tickRate)
			for _, c := range rm.clients {
				snap := rm.fight.Snapshot(c.player)
				bytes += len(snap)
				ticks++
				select {
				case c.out <- snap:
				default: // a slow client drops snapshots rather than stalling the loop
				}
			}
			rm.mu.Unlock()

		case <-stats.C:
			rm.mu.Lock()
			players := len(rm.clients)
			perTick := 0
			if ticks > 0 {
				perTick = bytes / ticks
			}
			rm.mu.Unlock()
			rm.hub.log.Info("arena room", "room", rm.id, "players", players, "bytes_per_tick", perTick)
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
	// The fight keys players by PlayerID, so a replacing connection keeps
	// the player's health, cooldowns and damage.
	rm.fight.Join(fighter)
	// The greeting goes into the client's buffer before the room's tick
	// can see it, so the client always reads welcome first.
	c.push(rm.fight.Welcome(c.player))
	roster := rm.fight.Roster()
	c.push(roster)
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
		rm.fight.Leave(c.player)
		roster := rm.fight.Roster()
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

// --- client --------------------------------------------------------------

// client is one websocket of one player inside one room.
type client struct {
	conn   *websocket.Conn
	player string
	out    chan []byte
	done   chan struct{} // closed once the client leaves the room
	once   sync.Once
}

// push queues a message without ever blocking the room.
func (c *client) push(msg []byte) {
	select {
	case c.out <- msg:
	default:
	}
}

// closeWith sends the given close code, then ends the socket. The client's
// side reads the code and knows why it was closed.
func (c *client) closeWith(code int, reason string) {
	c.once.Do(func() {
		if code != 0 {
			c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(writeWait))
		}
		c.conn.Close()
		close(c.done)
	})
}

// read applies the client's inputs to the fight, under the room's mutex.
// A silent socket is reaped after pongWait; a pong or an input resets the
// deadline.
func (c *client) read(rm *room) {
	defer rm.leave(c)

	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		var in Input
		if json.Unmarshal(data, &in) != nil {
			continue // garbage input: ignored, like the prototype's server
		}
		rm.mu.Lock()
		rm.fight.Input(c.player, in)
		rm.mu.Unlock()
	}
}

// write drains the client's queue into the socket, one message at a time,
// and pings so a dead socket is noticed even when the client is idle.
func (c *client) write(rm *room) {
	defer rm.leave(c)

	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	for {
		select {
		case msg := <-c.out:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ping.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				return
			}
		case <-c.done:
			return
		}
	}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// The proxy signature check in front of this handler is the real gate:
	// it proves the request came through Discord (or, in dev, from a local
	// browser). Whatever Origin it carries is fine.
	CheckOrigin: func(*http.Request) bool { return true },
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
