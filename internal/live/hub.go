package live

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/models"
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

	// heartbeatEvery is how often a dungeon room with someone connected
	// saves its run, progress or not: it keeps the row's LastSeenAt fresh.
	heartbeatEvery = 5 * time.Minute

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
	c := &client{conn: conn, out: make(chan []byte, clientBuffer), done: make(chan struct{})}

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

// serveDuel joins the duel the player named, or their open active duel. A
// player who may only watch joins as a spectator.
func (h *Hub) serveDuel(c *client, r *http.Request, playerID string) {
	if h.duels == nil {
		c.closeWith(closeNoDuel, "no_duel")
		return
	}
	ctx, cancel := sourceCtx()
	id, err := h.duels.Find(ctx, playerID, r.URL.Query().Get("duel"))
	cancel()
	if err != nil {
		if errors.Is(err, ErrNoDuel) {
			c.closeWith(closeNoDuel, "no_duel")
			return
		}
		h.log.Error("duel hub could not find the duel", "err", err, "player", playerID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	c.player = playerID

	for {
		rm := h.getDuelRoom("duel:"+id.String(), id, h.duels)
		if rm == nil {
			c.closeWith(websocket.CloseGoingAway, "server stopping")
			return
		}
		if rm.addClient(c) {
			return
		}
		// The room ended (or idled out) while joining: it is already
		// replaced by a fresh one, join that instead.
	}
}

// serveGrimm joins the player's own active solo Grimm fight. There is no
// fight id to name: the fight is whichever solo fight the player has, and
// nobody without one is admitted.
func (h *Hub) serveGrimm(c *client, r *http.Request, playerID string) {
	if h.grimm == nil {
		c.closeWith(closeNoDuel, "no_duel")
		return
	}
	ctx, cancel := sourceCtx()
	id, err := h.grimm.Find(ctx, playerID, "")
	cancel()
	if err != nil {
		if errors.Is(err, ErrNoDuel) {
			c.closeWith(closeNoDuel, "no_duel")
			return
		}
		h.log.Error("grimm hub could not find the fight", "err", err, "player", playerID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	c.player = playerID

	for {
		rm := h.getDuelRoom("grimm:"+id.String(), id, h.grimm)
		if rm == nil {
			c.closeWith(websocket.CloseGoingAway, "server stopping")
			return
		}
		if rm.addClient(c) {
			return
		}
		// The room ended (or idled out) while joining: it is already
		// replaced by a fresh one, join that instead.
	}
}

// getDuelRoom returns the fight's room under the given key, starting it on
// the first connection. A dead room is replaced; nil means the hub is
// stopped. Duel and grimm fights share the room code: they differ only in
// the source the room reads.
func (h *Hub) getDuelRoom(key string, id uuid.UUID, src DuelSource) *duelRoom {
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		return nil
	}
	if rm := h.duelRooms[key]; rm != nil && !rm.isDead() {
		h.mu.Unlock()
		return rm
	}
	h.mu.Unlock()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil
	}
	// A racing connection may have built the room meanwhile.
	if rm := h.duelRooms[key]; rm != nil && !rm.isDead() {
		return rm
	}
	rm := &duelRoom{
		hub:       h,
		id:        key,
		duelID:    id,
		src:       src,
		clients:   map[string]*client{},
		sides:     map[string]int{},
		seen:      map[*client]int{},
		delivered: map[*client]string{},
		gotEnd:    map[*client]bool{},
		idle:      time.NewTimer(h.idle),
		over:      make(chan struct{}),
	}
	h.duelRooms[key] = rm
	h.wg.Add(1)
	go rm.run()
	return rm
}

func (h *Hub) forgetDuel(rm *duelRoom) {
	h.mu.Lock()
	if h.duelRooms[rm.id] == rm {
		delete(h.duelRooms, rm.id)
	}
	h.mu.Unlock()
	h.wg.Done()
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

// serveArena joins the arena the Activity instance's guild is fighting:
// the instance must carry the player, the guild must have a running arena,
// and the player must be able to enter it. Every instance of the guild
// lands in the same room, keyed by the arena's id.
func (h *Hub) serveArena(c *client, r *http.Request, playerID string) {
	ctx := r.Context()
	instanceID := r.URL.Query().Get("instance")

	guildID, err := h.store.GuildOf(ctx, instanceID, playerID)
	if err != nil {
		if errors.Is(err, ErrForeignInstance) || errors.Is(err, activities.ErrNoInstance) {
			c.closeWith(closeForeignInst, "foreign_instance")
			return
		}
		h.log.Error("arena hub could not read the activity instance", "err", err, "instance", instanceID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}

	state, _, err := h.store.ActiveArena(ctx, guildID)
	if err != nil {
		h.log.Error("arena hub could not read the guild's arena", "err", err, "guild", guildID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	if state == nil {
		c.closeWith(closeNoArena, "no_arena")
		return
	}

	if err := h.store.Enter(ctx, state.ID, playerID); err != nil {
		switch {
		case errors.Is(err, arenas.ErrArenaOver):
			c.closeWith(closeArenaOver, "arena_over")
		case errors.Is(err, arenas.ErrNoSelectedCard):
			c.closeWith(closeNoCard, "no_card")
		default:
			h.log.Error("arena hub could not enter the arena", "err", err, "arena", state.ID, "player", playerID)
			c.closeWith(websocket.CloseInternalServerErr, "internal")
		}
		return
	}

	fighter, err := h.store.Fighter(ctx, playerID)
	if err != nil {
		if errors.Is(err, ErrNoSelectedCard) {
			c.closeWith(closeNoCard, "no_card")
			return
		}
		h.log.Error("arena hub could not load the fighter", "err", err, "player", playerID)
		c.closeWith(websocket.CloseInternalServerErr, "internal")
		return
	}
	// The damage the database already has shows on the player's bar until
	// they deal more.
	fighter.Dealt = float64(state.Damage[playerID])
	c.player = playerID

	for {
		rm, code, reason := h.getArenaRoom(state)
		if code != 0 {
			c.closeWith(code, reason)
			return
		}
		if rm.addClient(c, fighter) {
			return
		}
		// The room ended (or idled out) while joining: it is already
		// replaced by a fresh one, join that instead.
	}
}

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

// getArenaRoom returns the arena's live fight, building it from the row on
// the first connection. A finished room (its end screen still up, or idled
// out) is replaced. code is the websocket close code when the room cannot
// run at all; 0 means the room was returned.
func (h *Hub) getArenaRoom(state *arenas.ArenaState) (*room, int, string) {
	id := "arena:" + state.ID.String()
	h.mu.Lock()
	if h.stopped {
		h.mu.Unlock()
		return nil, websocket.CloseGoingAway, "server stopping"
	}
	if rm := h.rooms[id]; rm != nil && !rm.isDead() {
		h.mu.Unlock()
		return rm, 0, ""
	}
	h.mu.Unlock()

	// The row's freshest truth: the pool may have moved since ActiveArena,
	// and the arena may have ended meanwhile.
	loaded, err := h.store.LoadArena(context.Background(), state.ID)
	if err != nil {
		h.log.Error("arena hub could not load the arena", "err", err, "arena", state.ID)
		return nil, websocket.CloseInternalServerErr, "internal"
	}
	if loaded.Status != models.ArenaActive || !time.Now().Before(loaded.EndsAt) {
		return nil, closeArenaOver, "arena_over"
	}

	f := newArenaFight(loaded)
	rm := &room{
		hub:     h,
		id:      id,
		game:    f,
		fight:   f,
		arena:   newArenaRuntime(loaded),
		clients: map[string]*client{},
		idle:    time.NewTimer(h.idle),
		flush:   time.NewTicker(h.flushEvery),
		ended:   make(chan struct{}),
	}

	h.mu.Lock()
	// A racing connection may have built the room while the row loaded.
	if other := h.rooms[id]; other != nil && !other.isDead() {
		h.mu.Unlock()
		return other, 0, ""
	}
	h.rooms[id] = rm
	h.wg.Add(1)
	h.mu.Unlock()
	go rm.run()
	return rm, 0, ""
}

// newArenaFight builds the arena's fight from the row: the pool is the
// boss's health, the clock the row's deadline, and every player the row
// already counts as a hitter cannot grow the pool again.
func newArenaFight(state *arenas.ArenaState) *Fight {
	pool := &Pool{
		MaxHP:    float64(state.MaxHealth),
		Dealt:    float64(state.DamageDealt),
		Hitters:  hittersOf(state.Damage),
		TimeLeft: time.Until(state.EndsAt).Seconds(),
	}
	seed := time.Now().UnixNano()
	boss := Fighter{
		PlayerID: "boss",
		Card:     cards.Cards[state.BossType],
		Level:    state.BossLevel,
		IV:       practiceIV,
		Rarity:   practiceRarity,
	}
	return NewFight(boss, Options{Seed: seed, Pool: pool})
}

// hittersOf lists the players the row already counts, in id order so a
// rebuild is deterministic.
func hittersOf(damage map[string]int) []string {
	var out []string
	for id, d := range damage {
		if d > 0 {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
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

// arenaRuntime is what an arena room needs from the row besides the fight:
// which arena it saves to, and whether its fight is over.
type arenaRuntime struct {
	id   uuid.UUID
	done bool // the end screen was sent; flushes stop, the close follows
}

func newArenaRuntime(state *arenas.ArenaState) *arenaRuntime {
	return &arenaRuntime{id: state.ID}
}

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

// flushArena sends the fight's unflushed damage and pool growth to the
// store, applies the row's truth back into the fight, and ends the room
// when the store says the arena finished. Even an empty batch goes through,
// so the hub notices a loss the deadline job marked between flushes. A
// failed flush is logged and its damage re-queued for the next one.
func (rm *room) flushArena() *arenas.FlushResult {
	rm.mu.Lock()
	if rm.arena == nil || rm.arena.done {
		rm.mu.Unlock()
		return nil
	}
	damage := rm.fight.DamageSince()
	grow := rm.fight.TakeGrowth()
	rm.mu.Unlock()

	res, err := rm.hub.store.Flush(context.Background(), rm.arena.id, damage, grow)
	if err != nil {
		rm.hub.log.Error("arena flush failed", "err", err, "arena", rm.arena.id)
		rm.mu.Lock()
		for id, d := range damage {
			rm.fight.dealtSince[id] += float64(d)
		}
		rm.fight.growths += grow
		rm.mu.Unlock()
		return nil
	}

	switch res.Status {
	case models.ArenaWon, models.ArenaLost:
		rm.endArena(res)
	default:
		rm.mu.Lock()
		rm.fight.SetPool(float64(res.MaxHealth), float64(res.DamageDealt))
		rm.mu.Unlock()
	}
	return res
}

// endArena applies the arena's end to the fight, sends every client the end
// screen once, and closes them with 4010 after EndScreen. A nil result ends
// a fight whose own clock ran out before the row said so: no shares, the
// screen shows the escape.
func (rm *room) endArena(res *arenas.FlushResult) {
	won := res != nil && res.Status == models.ArenaWon

	msg := rm.endMessage(won, res)

	rm.mu.Lock()
	if rm.arena.done {
		rm.mu.Unlock()
		return
	}
	rm.arena.done = true
	if res != nil {
		rm.fight.SetPool(float64(res.MaxHealth), float64(res.DamageDealt))
	}
	rm.fight.End(won)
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
		rm.stop(closeArenaOver, "arena_over")
		close(rm.ended)
	}()
}

// endShare is one line of the end screen's loot table.
type endShare struct {
	Name   string `json:"name"`
	Damage int    `json:"damage"`
	Liens  int64  `json:"liens"`
	Top    bool   `json:"top"`
}

// endMessage renders the fight's end screen: won or lost, and the loot
// shares (empty on a loss) with the players' display names.
func (rm *room) endMessage(won bool, res *arenas.FlushResult) []byte {
	shares := make([]endShare, 0)
	var ids []string
	if res != nil {
		for _, s := range res.Shares {
			ids = append(ids, s.PlayerID)
		}
	}
	names, err := rm.hub.store.PlayerNames(context.Background(), ids)
	if err != nil {
		rm.hub.log.Error("arena end screen could not load the player names", "err", err, "arena", rm.arena.id)
	}
	if res != nil {
		for _, s := range res.Shares {
			shares = append(shares, endShare{Name: names[s.PlayerID], Damage: s.Damage, Liens: s.Liens, Top: s.Top})
		}
	}
	return mustJSON(map[string]any{"t": "end", "won": won, "shares": shares})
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

// --- state endpoint --------------------------------------------------------

// stateArena is the running arena the state endpoint shows: which one, what
// boss, and when it ends.
type stateArena struct {
	ID       string `json:"id"`
	Boss     string `json:"boss"`
	BossName string `json:"bossName"`
	EndsAt   int64  `json:"endsAt"`
}

// stateDungeon is the player's active run the state endpoint shows: which
// one, and how many dungeon uses they have left.
type stateDungeon struct {
	ID   string `json:"id"`
	Left int    `json:"left"`
}

type stateResponse struct {
	Arena  *stateArena `json:"arena"`
	NextAt *int64      `json:"nextAt"`
	// Dungeon is the player's active run, null when they have none.
	Dungeon *stateDungeon `json:"dungeon"`
	// DungeonsLeft is the player's dungeon uses, for the lobby's hint.
	DungeonsLeft int `json:"dungeonsLeft"`
	// Duel is the player's open active duel, null when they have none.
	Duel *stateDuel `json:"duel"`
	// Grimm is the player's active solo Grimm fight, null when they have
	// none.
	Grimm *stateDuel `json:"grimm"`
	// GrimmRewardsLeft is how many of today's Grimm fights can still pay
	// rewards, for the Home screen's badge.
	GrimmRewardsLeft int `json:"grimmRewardsLeft"`
	// ChannelDuels are the active duels of the channel the page asked
	// about, for a spectator to pick from.
	ChannelDuels []ChannelDuel `json:"channelDuels"`
}

// stateDuel is the player's open duel the state endpoint shows.
type stateDuel struct {
	ID string `json:"id"`
}

// serveState answers the Activity page's first question: is there an arena
// running in my guild right now? A player outside the instance learns
// nothing but the refusal.
func (h *Hub) serveState(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// The page sends the session on the query, like on the websocket; a
	// bearer header or the web session cookie work too.
	sessionID := r.URL.Query().Get("session")
	if sessionID == "" {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && strings.TrimSpace(token) != "" {
			sessionID = strings.TrimSpace(token)
		}
	}
	if sessionID == "" {
		if cookie, err := r.Cookie("session"); err == nil {
			sessionID = cookie.Value
		}
	}
	playerID, err := h.store.SessionPlayer(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, ErrBadSession) {
			writeStateJSON(rw, http.StatusUnauthorized, map[string]string{"error": "bad_session"})
			return
		}
		h.log.Error("arena state could not read the session", "err", err)
		writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}

	instanceID := r.URL.Query().Get("instance")
	guildID, err := h.store.GuildOf(r.Context(), instanceID, playerID)
	if err != nil {
		if errors.Is(err, ErrForeignInstance) || errors.Is(err, activities.ErrNoInstance) {
			writeStateJSON(rw, http.StatusForbidden, map[string]string{"error": "foreign_instance"})
			return
		}
		h.log.Error("arena state could not read the activity instance", "err", err, "instance", instanceID)
		writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}

	state, nextAt, err := h.store.ActiveArena(r.Context(), guildID)
	if err != nil {
		h.log.Error("arena state could not read the guild's arena", "err", err, "guild", guildID)
		writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}

	resp := stateResponse{ChannelDuels: []ChannelDuel{}}
	if nextAt != nil {
		unix := nextAt.Unix()
		resp.NextAt = &unix
	}
	if state != nil {
		name := state.BossType
		if def := cards.Cards[state.BossType]; def != nil {
			name = def.Name
		}
		resp.Arena = &stateArena{
			ID:       state.ID.String(),
			Boss:     state.BossType,
			BossName: name,
			EndsAt:   state.EndsAt.Unix(),
		}
	}

	left, err := h.store.DungeonsLeft(r.Context(), playerID)
	if err != nil {
		h.log.Error("arena state could not read the dungeon uses", "err", err, "player", playerID)
		writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	resp.DungeonsLeft = left

	run, err := h.store.ActiveRun(r.Context(), playerID)
	if err != nil {
		h.log.Error("arena state could not read the active run", "err", err, "player", playerID)
		writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	if run != nil {
		resp.Dungeon = &stateDungeon{ID: run.ID.String(), Left: left}
	}

	if h.duels != nil {
		id, err := h.duels.Find(r.Context(), playerID, "")
		switch {
		case err == nil:
			resp.Duel = &stateDuel{ID: id.String()}
		case errors.Is(err, ErrNoDuel):
		default:
			h.log.Error("arena state could not read the player's duel", "err", err, "player", playerID)
			writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
			return
		}
		if channel := r.URL.Query().Get("channel"); channel != "" {
			list, err := h.duels.ChannelDuels(r.Context(), channel)
			if err != nil {
				h.log.Error("arena state could not list the channel's duels", "err", err, "channel", channel)
				writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
				return
			}
			if list != nil {
				resp.ChannelDuels = list
			}
		}
	}

	if h.grimm != nil {
		id, err := h.grimm.Find(r.Context(), playerID, "")
		switch {
		case err == nil:
			resp.Grimm = &stateDuel{ID: id.String()}
		case errors.Is(err, ErrNoDuel):
		default:
			h.log.Error("arena state could not read the player's grimm fight", "err", err, "player", playerID)
			writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
			return
		}
		left, err := h.grimm.RewardsLeft(r.Context(), playerID)
		if err != nil {
			h.log.Error("arena state could not read the grimm rewards left", "err", err, "player", playerID)
			writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
			return
		}
		resp.GrimmRewardsLeft = left
	}

	writeStateJSON(rw, http.StatusOK, resp)
}

func writeStateJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(body)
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
func (c *client) read(rm clientRoom) {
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
		rm.input(c, data)
	}
}

// write drains the client's queue into the socket, one message at a time,
// and pings so a dead socket is noticed even when the client is idle.
func (c *client) write(rm clientRoom) {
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
