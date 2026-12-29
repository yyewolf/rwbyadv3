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

// arenaMode saves an arena's damage to its row and ends the fight when the row
// says so.
type arenaMode struct {
	id      uuid.UUID
	fight   *Fight
	flushed time.Time // when the last flush left
	failed  bool      // it did not go through: wait before the next
	busy    bool      // one is under way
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

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil, websocket.CloseGoingAway, "server stopping"
	}
	// A racing connection may have built the room while the row loaded.
	if other := h.rooms[id]; other != nil && !other.isDead() {
		return other, 0, ""
	}
	f := newArenaFight(loaded)
	return h.startRoom(id, f, &arenaMode{id: loaded.ID, fight: f, flushed: time.Now()}), 0, ""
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

// afterTick sends the unflushed damage and pool growth to the row every
// FlushEvery, and right away when the pool looks empty or the fight's clock
// ran out. Even an empty batch goes through, so the room notices a loss the
// deadline job marked between flushes.
func (m *arenaMode) afterTick(rm *room) {
	if m.busy || rm.endMsg != nil {
		return
	}
	since := time.Since(m.flushed)
	last := m.fight.Over()
	emptied := m.fight.PoolEmpty() && m.fight.hasPendingDamage()
	if since < rm.hub.flushEvery && (m.failed || !last && !emptied) {
		return
	}
	m.busy, m.flushed = true, time.Now()
	damage, grow := m.fight.DamageSince(), m.fight.TakeGrowth()
	rm.work.Go(func() { m.flush(rm, damage, grow, last) })
}

// flush saves one batch and applies the row's truth back into the fight. A
// failed one is queued again for the next. last marks the batch of a fight
// whose clock ran out: it is retried, then the fight ends whatever the row says.
func (m *arenaMode) flush(rm *room, damage map[string]int, grow int, last bool) {
	var res *arenas.FlushResult
	call := func(ctx context.Context) (err error) {
		res, err = rm.hub.store.Flush(ctx, m.id, damage, grow)
		return err
	}
	var err error
	if last {
		err = rm.retry("arena flush", call)
	} else {
		err = rm.try(call)
	}

	// The end screen names its players, so it is written before the lock.
	over := err == nil && (res.Status == models.ArenaWon || res.Status == models.ArenaLost)
	won := over && res.Status == models.ArenaWon
	var msg []byte
	switch {
	case over:
		msg = m.endMessage(rm, won, res)
	case last:
		msg = m.endMessage(rm, false, nil)
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()
	m.busy, m.failed = false, err != nil
	if err != nil {
		rm.hub.log.Error("arena flush failed", "err", err, "arena", m.id)
		m.fight.Requeue(damage, grow)
	} else {
		m.fight.SetPool(float64(res.MaxHealth), float64(res.DamageDealt))
	}
	if msg != nil {
		m.fight.End(won)
		rm.finish(msg, closeArenaOver, "arena_over")
	}
}

// close saves the damage dealt since the last flush, when the hub stops
// mid-fight.
func (m *arenaMode) close(rm *room) {
	rm.mu.Lock()
	pending := rm.endMsg == nil && m.fight.hasPendingDamage()
	damage, grow := m.fight.DamageSince(), m.fight.TakeGrowth()
	rm.mu.Unlock()
	if !pending {
		return
	}
	if err := rm.try(func(ctx context.Context) error {
		_, err := rm.hub.store.Flush(ctx, m.id, damage, grow)
		return err
	}); err != nil {
		rm.hub.log.Error("arena flush failed", "err", err, "arena", m.id)
	}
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
func (m *arenaMode) endMessage(rm *room, won bool, res *arenas.FlushResult) []byte {
	shares := make([]endShare, 0)
	var ids []string
	if res != nil {
		for _, s := range res.Shares {
			ids = append(ids, s.PlayerID)
		}
	}
	var names map[string]string
	if err := rm.try(func(ctx context.Context) (err error) {
		names, err = rm.hub.store.PlayerNames(ctx, ids)
		return err
	}); err != nil {
		rm.hub.log.Error("arena end screen could not load the player names", "err", err, "arena", m.id)
	}
	if res != nil {
		for _, s := range res.Shares {
			shares = append(shares, endShare{Name: names[s.PlayerID], Damage: s.Damage, Liens: s.Liens, Top: s.Top})
		}
	}
	return mustJSON(map[string]any{"t": "end", "won": won, "shares": shares})
}
