package live

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/yyewolf/rwbyadv3/internal/activities"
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
