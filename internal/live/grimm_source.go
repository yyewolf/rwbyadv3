package live

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// grimmNotes are the reward lines a finishing pick produced, kept so the
// fight's end screen still shows them when it is rendered again later, by
// this connection or a reconnect inside the end screen.
type grimmNotes struct {
	lines []string
	at    time.Time
}

// grimmSource adapts the PvE engine to the source the duel room talks to,
// plus the flee and the rewards count a Grimm fight has and a duel has not.
// The messages are the duels' own builders over the fight's snapshots, so
// the two modes cannot drift.
type grimmSource struct {
	e *pve.Engine

	mu    sync.Mutex
	notes map[uuid.UUID]grimmNotes
}

// NewGrimmSource adapts the PvE engine to the GrimmSource the hub uses.
func NewGrimmSource(e *pve.Engine) GrimmSource {
	return &grimmSource{e: e, notes: map[uuid.UUID]grimmNotes{}}
}

// load reads a fight's row by id, mapping a missing row to ErrNoDuel like
// the duel source maps a missing duel.
func (s *grimmSource) load(ctx context.Context, id uuid.UUID) (*models.PveFight, error) {
	f, err := s.e.Load(ctx, id)
	if err != nil {
		if models.IsNotFound(err) {
			return nil, ErrNoDuel
		}
		return nil, err
	}
	return f, nil
}

// Find resolves the fight to show: always the caller's own active solo
// fight, whatever duelID the socket carried.
func (s *grimmSource) Find(ctx context.Context, playerID, duelID string) (uuid.UUID, error) {
	f, err := s.e.OpenSolo(ctx, playerID)
	if err != nil {
		return uuid.Nil(), err
	}
	if f == nil {
		return uuid.Nil(), ErrNoDuel
	}
	return f.ID, nil
}

func (s *grimmSource) Version(ctx context.Context, id uuid.UUID) (string, error) {
	f, err := s.load(ctx, id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%s:%d", len(f.Choices.V), f.Status, f.Missed), nil
}

func (s *grimmSource) Side(ctx context.Context, id uuid.UUID, playerID string) (int, error) {
	f, err := s.load(ctx, id)
	if err != nil {
		return -1, err
	}
	if f.PlayerID == playerID {
		return 0, nil
	}
	return -1, nil
}

func (s *grimmSource) Messages(ctx context.Context, id uuid.UUID, viewer string, watching int) (state, turn, end []byte, err error) {
	f, err := s.load(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	log, err := duels.ReplayFighters(s.e.Library(), f.Fighters.V, f.Seed, f.Choices.V)
	if err != nil {
		return nil, nil, nil, err
	}

	side := -1
	if f.PlayerID == viewer {
		side = 0
	}
	state = duels.StateMessageOf(duels.ViewInput{
		Fighters: f.Fighters.V,
		Turn:     len(f.Choices.V) + 1,
		Deadline: f.TurnDeadline,
		Status:   string(f.Status),
		Side:     side,
		Locked:   [2]bool{},
		Watching: watching,
	}, log.Fight)
	if n := len(log.Turns); n > 0 {
		turn = duels.TurnMessage(n, log.Turns[n-1])
	}
	if f.Status == models.PveFinished && f.Result != nil {
		end = duels.EndMessageOf(grimmWinner(*f.Result), string(*f.Result), s.notesFor(id), duels.RecapOf(log))
	}
	return state, turn, end, nil
}

// grimmWinner maps a fight's outcome to the end screen's winner side: the
// player on a win, the Grimm on a loss, nobody on a draw, a flee or a
// timeout.
func grimmWinner(r models.PveResult) int {
	switch r {
	case models.PveResultWin:
		return 0
	case models.PveResultLoss:
		return 1
	default:
		return -1
	}
}

func (s *grimmSource) Pick(ctx context.Context, id uuid.UUID, playerID, choice string) error {
	// The row holds the turn the fight waits on: the room relays a pick
	// whenever it arrives, so the source names the turn itself.
	f, err := s.e.Load(ctx, id)
	if err != nil {
		return s.pickError(err)
	}
	out, err := s.e.Pick(ctx, id, playerID, choice, len(f.Choices.V)+1)
	if err != nil {
		return s.pickError(err)
	}
	if out.Finished {
		s.rememberNotes(id, out.Notes)
	}
	return nil
}

// pickError maps an engine error to its user-facing text; anything
// unmapped becomes one generic line the room relays as an err message.
func (s *grimmSource) pickError(err error) error {
	if msg := pve.Friendly(err); msg != "" {
		return errors.New(msg)
	}
	slog.Warn("grimm pick failed", "err", err)
	return errors.New("Something went wrong with that move.")
}

// rememberNotes keeps a finishing pick's reward lines and drops the entries
// kept for more than ten minutes, so the map stays bounded.
func (s *grimmSource) rememberNotes(id uuid.UUID, lines []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// The engine writes these lines in Discord markdown; the Activity shows
	// plain text, so the bold markers go.
	plain := make([]string, len(lines))
	for i, l := range lines {
		plain[i] = strings.ReplaceAll(l, "**", "")
	}
	lines = plain
	now := time.Now()
	for fightID, n := range s.notes {
		if now.Sub(n.at) > 10*time.Minute {
			delete(s.notes, fightID)
		}
	}
	s.notes[id] = grimmNotes{lines: lines, at: now}
}

// notesFor reads the reward lines kept for a fight, nil when there are
// none: a fight finished by a timeout or viewed after a restart has no
// pick outcome to remember them from.
func (s *grimmSource) notesFor(id uuid.UUID) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n, ok := s.notes[id]; ok {
		return n.lines
	}
	return nil
}

// Flee ends the fight as fled. A flee of a fight that already ended is a
// no-op, so a double flee, or one that races the fight's end, stays
// harmless; anything else goes through the engine and a refusal surfaces
// as the room's err message. Engine failures are logged and the player sees
// one generic line, never the raw error.
func (s *grimmSource) Flee(ctx context.Context, id uuid.UUID, playerID string) error {
	f, err := s.load(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNoDuel) {
			return nil
		}
		slog.Warn("grimm flee could not load the fight", "err", err)
		return errors.New("Could not flee right now.")
	}
	if f.Status != models.PveActive {
		return nil
	}
	if err := s.e.Flee(ctx, playerID); err != nil {
		if msg := pve.Friendly(err); msg != "" {
			return errors.New(msg)
		}
		slog.Warn("grimm flee failed", "err", err)
		return errors.New("Could not flee right now.")
	}
	return nil
}

func (s *grimmSource) RewardsLeft(ctx context.Context, playerID string) (int, error) {
	return s.e.RewardsLeft(ctx, playerID)
}

func (s *grimmSource) ChannelDuels(ctx context.Context, channelID string) ([]ChannelDuel, error) {
	// Grimm fights are one player's own: none is ever offered to spectators.
	return []ChannelDuel{}, nil
}
