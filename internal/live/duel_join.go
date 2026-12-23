package live

import (
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/gorilla/websocket"
)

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
