package live

import (
	"context"
	"errors"
	"log/slog"

	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"uuid"
)

// ErrNoDuel reports that there is no duel to show.
var ErrNoDuel = errors.New("live: no such duel")

// DuelSource is what the duel room needs from the duel engine. The hub
// depends on this interface; NewDuelSource adapts the real engine.
type DuelSource interface {
	// Find resolves which duel to show: duelID when not empty, else the player's open active duel. ErrNoDuel when none.
	Find(ctx context.Context, playerID, duelID string) (uuid.UUID, error)
	// Version is a cheap fingerprint of the row (turns played, pending flags, status) to detect changes when polling.
	Version(ctx context.Context, id uuid.UUID) (string, error)
	// Side is 0 or 1 for a fighter, -1 for a spectator.
	Side(ctx context.Context, id uuid.UUID, playerID string) (int, error)
	// Messages: state is the JSON `state` message for that viewer; turn is the last resolved turn's `turn` message (nil before turn 1); end is the `end` message once finished, else nil.
	Messages(ctx context.Context, id uuid.UUID, viewer string, watching int) (state, turn, end []byte, err error)
	// Pick plays a fighter's move; the error's Error() is user-facing text.
	Pick(ctx context.Context, id uuid.UUID, playerID, choice string) error
	// ChannelDuels lists active duels whose message is in the channel.
	ChannelDuels(ctx context.Context, channelID string) ([]ChannelDuel, error)
}

// ChannelDuel is an active duel offered to a spectator.
type ChannelDuel struct {
	ID    string    `json:"id"`
	Names [2]string `json:"names"`
	Turn  int       `json:"turn"`
}

// GrimmSource is a DuelSource over solo Grimm fights, plus the two calls
// only a Grimm fight has: fleeing it and reading how many of today's fights
// can still pay rewards.
type GrimmSource interface {
	DuelSource
	// Flee ends the fight as fled; a fight that already ended stays ended.
	Flee(ctx context.Context, id uuid.UUID, playerID string) error
	// RewardsLeft is how many of today's Grimm fights can still pay rewards.
	RewardsLeft(ctx context.Context, playerID string) (int, error)
}

// NewDuelSource adapts the duel engine to the DuelSource the hub uses.
func NewDuelSource(e *duels.Engine) DuelSource { return &engineSource{e: e} }

type engineSource struct{ e *duels.Engine }

func (s *engineSource) load(ctx context.Context, id uuid.UUID) (*models.Duel, error) {
	d, err := s.e.Load(ctx, id)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, ErrNoDuel
		}
		return nil, err
	}
	return d, nil
}

func (s *engineSource) Find(ctx context.Context, playerID, duelID string) (uuid.UUID, error) {
	if duelID != "" {
		id, err := uuid.Parse(duelID)
		if err != nil {
			return uuid.Nil(), ErrNoDuel
		}
		d, err := s.load(ctx, id)
		if err != nil {
			return uuid.Nil(), err
		}
		if !playable(d.Status) {
			return uuid.Nil(), ErrNoDuel
		}
		return d.ID, nil
	}

	d, err := s.e.OpenDuel(ctx, playerID)
	if err != nil {
		return uuid.Nil(), err
	}
	if d == nil || d.Status != models.DuelActive {
		return uuid.Nil(), ErrNoDuel
	}
	return d.ID, nil
}

// playable reports whether a duel in that status can be shown: pending,
// declined and expired duels never had a fight to render.
func playable(status models.DuelStatus) bool {
	return status == models.DuelActive || status == models.DuelFinished
}

func (s *engineSource) Version(ctx context.Context, id uuid.UUID) (string, error) {
	d, err := s.load(ctx, id)
	if err != nil {
		return "", err
	}
	return duels.DuelVersion(d), nil
}

func (s *engineSource) Side(ctx context.Context, id uuid.UUID, playerID string) (int, error) {
	d, err := s.load(ctx, id)
	if err != nil {
		return -1, err
	}
	return duels.DuelSide(d, playerID), nil
}

func (s *engineSource) Messages(ctx context.Context, id uuid.UUID, viewer string, watching int) (state, turn, end []byte, err error) {
	d, err := s.load(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	log, err := duels.Replay(s.e.Library(), d)
	if err != nil {
		return nil, nil, nil, err
	}

	state = duels.StateMessage(d, log.Fight, viewer, watching)
	if n := len(log.Turns); n > 0 {
		turn = duels.TurnMessage(n, log.Turns[n-1])
	}
	if d.Status == models.DuelFinished {
		// The rewards are granted at finish and not stored, so the notes are empty.
		end = duels.EndMessage(d, nil, duels.RecapOf(log))
	}
	return state, turn, end, nil
}

func (s *engineSource) Pick(ctx context.Context, id uuid.UUID, playerID, choice string) error {
	_, err := s.e.Pick(ctx, id, playerID, choice)
	if err == nil {
		return nil
	}
	if msg := duels.FriendlyError(err); msg != "" {
		return errors.New(msg)
	}
	slog.Warn("duel pick failed", "err", err, "duel_id", id)
	return errors.New("Something went wrong with that move.")
}

func (s *engineSource) ChannelDuels(ctx context.Context, channelID string) ([]ChannelDuel, error) {
	ds, err := s.e.ActiveInChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	out := make([]ChannelDuel, 0, len(ds))
	for _, d := range ds {
		out = append(out, ChannelDuel{ID: d.ID.String(), Names: duels.FighterNames(d), Turn: len(d.Choices.V) + 1})
	}
	return out, nil
}
