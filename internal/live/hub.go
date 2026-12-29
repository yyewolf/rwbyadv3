package live

import (
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// The application close codes the hub sends, in the 4000–4999 range.
const (
	closeReplaced    = 4001 // the same player opened the arena elsewhere
	closeNoCard      = 4003 // the player has no selected card
	closeBadSession  = 4004 // the session id is unknown or expired
	closeNoArena     = 4005 // the guild has no running arena
	closeForeignInst = 4006 // the player is not in this Activity instance
	closeArenaOver   = 4010 // the arena ended; sent after the end screen
	closeRunOver     = 4011 // the dungeon run ended; sent after the end screen
	closeNoRun       = 4012 // the player has no active dungeon run
	closeNoDuel      = 4013 // the player has no duel to show
	closeDuelOver    = 4014 // the duel ended; sent after the end screen
)

const (
	// clientBuffer is how many messages a slow client may be behind before
	// it loses its socket.
	clientBuffer = 64
	writeWait    = 5 * time.Second
	// A socket is dead when nothing arrives for pongWait: the server pings
	// every pingEvery, so a healthy client answers or sends inputs.
	pongWait  = 60 * time.Second
	pingEvery = 30 * time.Second
	// statsEvery is how often a room logs its size and snapshot bytes.
	statsEvery = 30 * time.Second

	// heartbeatEvery is how often a dungeon room with someone connected
	// saves its run, progress or not: it keeps the row's LastSeenAt fresh.
	heartbeatEvery = 5 * time.Minute

	// storeTimeout bounds one store call made by a room.
	storeTimeout = 10 * time.Second

	// flushEvery is how often an arena room saves its damage to the row.
	flushEvery = 3 * time.Second
	// endScreen is how long an arena fight's end screen stays up before
	// the room closes its clients.
	endScreen = 8 * time.Second

	// duelPoll is how often a duel room looks for changes the engine made
	// without the room's help, like a turn that timed out.
	duelPoll = time.Second

	// defaultRoom hosts connections that sent no room id: one shared
	// practice room, handy for local tests.
	defaultRoom = "default"
)

// HubOptions tune the hub. IdleStop is how long a room with nobody
// connected keeps running (its fight state included) before it is stopped.
// FlushEvery is how often an arena room saves its damage to the arena row,
// and EndScreen how long an arena fight's end screen stays up before the
// room closes. Duels is the duel engine's view for duel rooms (nil closes
// mode=duel with 4013), Grimm the PvE engine's view for grimm rooms (nil
// closes mode=grimm the same way) and DuelPoll how often a duel room looks
// for changes.
type HubOptions struct {
	IdleStop   time.Duration
	FlushEvery time.Duration
	EndScreen  time.Duration
	Duels      DuelSource
	Grimm      GrimmSource
	DuelPoll   time.Duration
	Logger     *slog.Logger
}

// Hub runs the live fights: one room per practice room id or arena, one
// goroutine per room stepping its fight at 20 Hz and sending snapshots to
// its clients.
type Hub struct {
	store      Store
	idle       time.Duration
	flushEvery time.Duration
	endScreen  time.Duration
	duels      DuelSource
	grimm      GrimmSource
	duelPoll   time.Duration
	log        *slog.Logger

	mu        sync.Mutex
	rooms     map[string]*room
	duelRooms map[string]*duelRoom
	stopping  chan struct{}
	stopped   bool
	wg        sync.WaitGroup
}

// storeRetries are the waits between the tries of a store call that must not be
// lost: paying a run out, or the last damage of an arena.
var storeRetries = []time.Duration{250 * time.Millisecond, time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second}

// NewHub builds a hub over the given store. Rooms stop themselves after
// IdleStop (60 s by default) with nobody connected; arena rooms flush every
// FlushEvery (3 s) and hold the end screen for EndScreen (8 s).
func NewHub(store Store, opts HubOptions) *Hub {
	if opts.IdleStop <= 0 {
		opts.IdleStop = 60 * time.Second
	}
	if opts.FlushEvery <= 0 {
		opts.FlushEvery = flushEvery
	}
	if opts.EndScreen <= 0 {
		opts.EndScreen = endScreen
	}
	if opts.DuelPoll <= 0 {
		opts.DuelPoll = duelPoll
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Hub{
		store:      store,
		idle:       opts.IdleStop,
		flushEvery: opts.FlushEvery,
		endScreen:  opts.EndScreen,
		duels:      opts.Duels,
		grimm:      opts.Grimm,
		duelPoll:   opts.DuelPoll,
		log:        opts.Logger,
		rooms:      map[string]*room{},
		duelRooms:  map[string]*duelRoom{},
		stopping:   make(chan struct{}),
	}
}

// Handler serves GET /apis/arena/ws?session=…&mode=arena&instance=… or
// …&mode=practice&room=…. Mount it behind discordproxy.RequireProxy, as
// web/routes.go does.
func (h *Hub) Handler() http.Handler {
	return http.HandlerFunc(h.serveWS)
}

// StateHandler serves GET /apis/arena/state?session=…&instance=…: the
// running arena of the instance's guild, or the time until the next one.
// Mount it behind discordproxy.RequireProxy, next to the websocket.
func (h *Hub) StateHandler() http.Handler {
	return http.HandlerFunc(h.serveState)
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
	c := newClient(conn)

	// A browser cannot set headers on a websocket: the session rides the
	// query. A web session cookie still works, like on the other routes.
	sessionID := r.URL.Query().Get("session")
	if sessionID == "" {
		if cookie, err := r.Cookie("session"); err == nil {
			sessionID = cookie.Value
		}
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

	// Arena mode: the Activity instance's guild picks the running arena.
	// Everything else is a practice room, as before the arenas landed.
	if r.URL.Query().Get("mode") == "arena" {
		h.serveArena(c, r, playerID)
		return
	}

	// A duel: fighters and spectators of one turn-based fight.
	if r.URL.Query().Get("mode") == "duel" {
		h.serveDuel(c, r, playerID)
		return
	}

	// A solo Grimm fight: the player's own active fight, played on the
	// same room code as a duel.
	if r.URL.Query().Get("mode") == "grimm" {
		h.serveGrimm(c, r, playerID)
		return
	}

	// A real dungeon run: it fights with the card recorded on the run row,
	// so the player's current selection does not matter here.
	if r.URL.Query().Get("mode") == "dungeon" {
		h.serveDungeonRun(c, r, playerID)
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

	// Dungeon practice: the player's own run over a fresh floor, nothing
	// persisted. It ends on its own; the room holds the end screen, then
	// closes with 4011.
	if r.URL.Query().Get("mode") == "dungeon-practice" {
		h.serveDungeonPractice(c, fighter)
		return
	}

	// Everyone in the channel shares one practice room.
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

func (h *Hub) forget(rm *room) {
	h.mu.Lock()
	if h.rooms[rm.id] == rm {
		delete(h.rooms, rm.id)
	}
	h.mu.Unlock()
	h.wg.Done()
}
