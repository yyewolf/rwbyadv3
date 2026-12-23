package live

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"
	"uuid"

	"github.com/gorilla/websocket"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// arenaRuntime is what an arena room needs from the row besides the fight:
// which arena it saves to, and whether its fight is over.
type arenaRuntime struct {
	id   uuid.UUID
	done bool // the end screen was sent; flushes stop, the close follows
}

func newArenaRuntime(state *arenas.ArenaState) *arenaRuntime {
	return &arenaRuntime{id: state.ID}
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
