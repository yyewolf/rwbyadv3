package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
)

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

// refusal is a state request the page may not make: its status and the code the
// page reads.
type refusal struct {
	status int
	code   string
}

func (e *refusal) Error() string { return e.code }

// serveState answers the Activity page's first question: is there an arena
// running in my guild right now? A player outside the instance learns
// nothing but the refusal.
func (h *Hub) serveState(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(rw, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	resp, err := h.state(r)
	if refused, ok := errors.AsType[*refusal](err); ok {
		writeStateJSON(rw, refused.status, map[string]string{"error": refused.code})
		return
	}
	if err != nil {
		h.log.Error("could not build the arena state", "err", err)
		writeStateJSON(rw, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	writeStateJSON(rw, http.StatusOK, resp)
}

// stateSession is the request's session id. The page sends it on the query,
// like on the websocket; a bearer header or the web session cookie work too.
func stateSession(r *http.Request) string {
	if id := r.URL.Query().Get("session"); id != "" {
		return id
	}
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && strings.TrimSpace(token) != "" {
		return strings.TrimSpace(token)
	}
	if cookie, err := r.Cookie("session"); err == nil {
		return cookie.Value
	}
	return ""
}

// state gathers what the page opens on. Its error is a *refusal when the
// request is not the player's to make.
func (h *Hub) state(r *http.Request) (*stateResponse, error) {
	ctx, query := r.Context(), r.URL.Query()

	playerID, err := h.store.SessionPlayer(ctx, stateSession(r))
	if errors.Is(err, ErrBadSession) {
		return nil, &refusal{http.StatusUnauthorized, "bad_session"}
	}
	if err != nil {
		return nil, fmt.Errorf("read the session: %w", err)
	}

	instanceID := query.Get("instance")
	guildID, err := h.store.GuildOf(ctx, instanceID, playerID)
	if errors.Is(err, ErrForeignInstance) || errors.Is(err, activities.ErrNoInstance) {
		return nil, &refusal{http.StatusForbidden, "foreign_instance"}
	}
	if err != nil {
		return nil, fmt.Errorf("read activity instance %s: %w", instanceID, err)
	}

	resp := &stateResponse{ChannelDuels: []ChannelDuel{}}

	arena, nextAt, err := h.store.ActiveArena(ctx, guildID)
	if err != nil {
		return nil, fmt.Errorf("read the arena of guild %s: %w", guildID, err)
	}
	if nextAt != nil {
		resp.NextAt = new(nextAt.Unix())
	}
	if arena != nil {
		resp.Arena = arenaOf(arena)
	}

	resp.DungeonsLeft, err = h.store.DungeonsLeft(ctx, playerID)
	if err != nil {
		return nil, fmt.Errorf("read the dungeon uses of player %s: %w", playerID, err)
	}
	run, err := h.store.ActiveRun(ctx, playerID)
	if err != nil {
		return nil, fmt.Errorf("read the active run of player %s: %w", playerID, err)
	}
	if run != nil {
		resp.Dungeon = &stateDungeon{ID: run.ID.String(), Left: resp.DungeonsLeft}
	}

	if h.duels != nil {
		if resp.Duel, err = openFight(ctx, h.duels, playerID); err != nil {
			return nil, fmt.Errorf("read the duel of player %s: %w", playerID, err)
		}
		if channel := query.Get("channel"); channel != "" {
			duels, err := h.duels.ChannelDuels(ctx, channel)
			if err != nil {
				return nil, fmt.Errorf("list the duels of channel %s: %w", channel, err)
			}
			if duels != nil {
				resp.ChannelDuels = duels
			}
		}
	}

	if h.grimm != nil {
		if resp.Grimm, err = openFight(ctx, h.grimm, playerID); err != nil {
			return nil, fmt.Errorf("read the grimm fight of player %s: %w", playerID, err)
		}
		if resp.GrimmRewardsLeft, err = h.grimm.RewardsLeft(ctx, playerID); err != nil {
			return nil, fmt.Errorf("read the grimm rewards left of player %s: %w", playerID, err)
		}
	}
	return resp, nil
}

// arenaOf is the guild's running arena as the page shows it.
func arenaOf(a *arenas.ArenaState) *stateArena {
	name := a.BossType
	if def := cards.Cards[a.BossType]; def != nil {
		name = def.Name
	}
	return &stateArena{
		ID:       a.ID.String(),
		Boss:     a.BossType,
		BossName: name,
		EndsAt:   a.EndsAt.Unix(),
	}
}

// openFight is the player's open fight of a source, nil when there is none.
func openFight(ctx context.Context, source DuelSource, playerID string) (*stateDuel, error) {
	id, err := source.Find(ctx, playerID, "")
	if errors.Is(err, ErrNoDuel) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &stateDuel{ID: id.String()}, nil
}

func writeStateJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(body)
}
