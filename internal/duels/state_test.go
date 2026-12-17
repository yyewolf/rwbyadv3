package duels

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func testDuel() *models.Duel {
	return &models.Duel{
		ChallengerID: "100",
		OpponentID:   "200",
		Status:       models.DuelPending,
	}
}

func activeDuel() (*models.Duel, State) {
	d := testDuel()
	d.Status = models.DuelActive
	return d, FromDuel(d)
}

func ptr(s string) *string { return &s }

func TestAcceptTransitions(t *testing.T) {
	tests := []struct {
		name    string
		status  models.DuelStatus
		wantErr bool
		want    models.DuelStatus
	}{
		{"pending accepts", models.DuelPending, false, models.DuelActive},
		{"active refuses", models.DuelActive, true, models.DuelActive},
		{"finished refuses", models.DuelFinished, true, models.DuelFinished},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := testDuel()
			d.Status = tt.status
			state, err := FromDuel(d).Accept()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Accept() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if state.Status != tt.want {
				t.Errorf("status = %q, want %q", state.Status, tt.want)
			}
		})
	}
}

func TestDeclineAndExpire(t *testing.T) {
	d := testDuel()

	state, err := FromDuel(d).Expire()
	if err != nil || state.Status != models.DuelExpired {
		t.Fatalf("Expire() = %q, %v", state.Status, err)
	}

	// An accepted duel is never expired by a late job.
	d2 := testDuel()
	d2.Status = models.DuelActive
	state, err = FromDuel(d2).Expire()
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != models.DuelActive {
		t.Errorf("an active duel became %q", state.Status)
	}

	d3 := testDuel()
	state, err = FromDuel(d3).Decline()
	if err != nil || state.Status != models.DuelDeclined {
		t.Fatalf("Decline() = %q, %v", state.Status, err)
	}
}

func TestRecordChoice(t *testing.T) {
	tests := []struct {
		name     string
		choices  [2]*string // pre-set pendings
		side     Side
		missed   [2]int
		wantErr  bool
		wantMiss [2]int
	}{
		{
			name:     "first pick lands",
			side:     SideChallenger,
			wantMiss: [2]int{0, 0},
		},
		{
			name:     "a pick made in time resets the missed counter",
			side:     SideOpponent,
			missed:   [2]int{1, 1},
			wantMiss: [2]int{1, 0},
		},
		{
			name:    "a second pick is refused",
			choices: [2]*string{ptr("petal_dash"), nil},
			side:    SideChallenger,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, state := activeDuel()
			state.Pending = tt.choices
			state.Missed = tt.missed

			state, err := state.RecordChoice(tt.side, "petal_dash")
			if (err != nil) != tt.wantErr {
				t.Fatalf("RecordChoice() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if state.Pending[tt.side] == nil || *state.Pending[tt.side] != "petal_dash" {
				t.Errorf("pending = %v, want petal_dash", state.Pending[tt.side])
			}
			if state.Missed != tt.wantMiss {
				t.Errorf("missed = %v, want %v", state.Missed, tt.wantMiss)
			}
		})
	}
}

func TestResolveTurn(t *testing.T) {
	_, state := activeDuel()
	state, _ = state.RecordChoice(SideChallenger, "petal_dash")
	state, _ = state.RecordChoice(SideOpponent, "semblance")

	state = state.ResolveTurn()

	if len(state.Choices) != 1 || state.Choices[0] != (models.DuelChoices{"petal_dash", "semblance"}) {
		t.Errorf("choices = %v", state.Choices)
	}
	if state.Pending[0] != nil || state.Pending[1] != nil {
		t.Error("pendings were not cleared")
	}
	if state.Turn() != 2 {
		t.Errorf("turn = %d, want 2", state.Turn())
	}
}

func TestTimeoutTurn(t *testing.T) {
	tests := []struct {
		name       string
		missed     [2]int
		pending    [2]*string
		wantMissed [2]int
		wantStatus models.DuelStatus
		wantWinner int
		wantLocked bool
		wantFirst  string
	}{
		{
			name:       "both miss once: both get the default and play on",
			missed:     [2]int{0, 0},
			wantMissed: [2]int{1, 1},
			wantStatus: models.DuelActive,
			wantWinner: -1,
			wantLocked: true,
			wantFirst:  "take_cover",
		},
		{
			name:       "one real pick resets only that side",
			missed:     [2]int{0, 0},
			pending:    [2]*string{ptr("petal_dash"), nil},
			wantMissed: [2]int{0, 1},
			wantStatus: models.DuelActive,
			wantWinner: -1,
			wantLocked: true,
			wantFirst:  "petal_dash",
		},
		{
			name:       "two consecutive misses forfeit",
			missed:     [2]int{1, 0},
			wantMissed: [2]int{2, 1},
			wantStatus: models.DuelFinished,
			wantWinner: int(SideOpponent),
		},
		{
			name:       "both miss twice: a draw",
			missed:     [2]int{1, 1},
			wantMissed: [2]int{2, 2},
			wantStatus: models.DuelFinished,
			wantWinner: -1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, state := activeDuel()
			state.Missed = tt.missed
			state.Pending = tt.pending

			state = state.TimeoutTurn([2]string{"take_cover", "take_cover"})

			if state.Missed != tt.wantMissed {
				t.Errorf("missed = %v, want %v", state.Missed, tt.wantMissed)
			}
			if state.Status != tt.wantStatus {
				t.Errorf("status = %q, want %q", state.Status, tt.wantStatus)
			}
			if state.Winner != tt.wantWinner {
				t.Errorf("winner = %d, want %d", state.Winner, tt.wantWinner)
			}
			// The engine resolves the turn, so the state machine never does.
			if len(state.Choices) != 0 {
				t.Errorf("turns resolved = %d, want 0: the engine resolves the pair", len(state.Choices))
			}
			if tt.wantLocked {
				if !state.bothLocked() {
					t.Fatalf("pending = %v, want both sides locked for the engine", state.Pending)
				}
				if got := *state.Pending[0]; got != tt.wantFirst {
					t.Errorf("the challenger's locked choice = %q, want %q", got, tt.wantFirst)
				}
				if got := *state.Pending[1]; got != "take_cover" {
					t.Errorf("the opponent's locked choice = %q, want take_cover", got)
				}
			}
		})
	}
}

func TestForfeit(t *testing.T) {
	_, state := activeDuel()
	state = state.Forfeit(SideChallenger)

	if !state.Finished || state.Status != models.DuelFinished {
		t.Errorf("status = %q", state.Status)
	}
	if state.Winner != int(SideOpponent) {
		t.Errorf("winner = %d, want the opponent", state.Winner)
	}
	if state.EndReason != models.DuelEndForfeit {
		t.Errorf("reason = %q, want forfeit", state.EndReason)
	}
}

func TestFromDuelRoundTrip(t *testing.T) {
	d := testDuel()
	d.Status = models.DuelFinished
	winner := "200"
	d.WinnerID = &winner
	reason := models.DuelEndKnockout
	d.EndReason = &reason
	d.Choices.V = []models.DuelChoices{{"a", "b"}, {"c", "semblance"}}

	state := FromDuel(d)
	if state.Winner != int(SideOpponent) {
		t.Errorf("winner = %d, want the opponent", state.Winner)
	}

	state.Apply(d)
	if d.WinnerID == nil || *d.WinnerID != "200" {
		t.Errorf("winner id = %v, want 200", d.WinnerID)
	}
	if d.EndReason == nil || *d.EndReason != models.DuelEndKnockout {
		t.Errorf("end reason = %v", d.EndReason)
	}
	if len(d.Choices.V) != 2 {
		t.Errorf("choices = %v", d.Choices.V)
	}

	// A draw keeps the winner nil.
	d2 := testDuel()
	d2.Status = models.DuelFinished
	state = FromDuel(d2)
	if state.Winner != -1 {
		t.Errorf("draw winner = %d, want -1", state.Winner)
	}
	state.Apply(d2)
	if d2.WinnerID != nil {
		t.Errorf("draw winner id = %v, want nil", d2.WinnerID)
	}
}

func TestSideOf(t *testing.T) {
	d := testDuel()
	if sideOf(d, "100") != SideChallenger {
		t.Error("the challenger is not side 0")
	}
	if sideOf(d, "200") != SideOpponent {
		t.Error("the opponent is not side 1")
	}
	if sideOf(d, "300") != -1 {
		t.Error("a stranger got a side")
	}
}

// TestSnapshotUsesEffectiveIV pins the fighter snapshot's Value at
// IV + EV, allowed past 100.
func TestSnapshotUsesEffectiveIV(t *testing.T) {
	c := &models.Card{CardType: "ruby", IndividualValue: 90, EffortValue: 1500}
	if got := snapshot(c).IV; got != 105 {
		t.Errorf("snapshot().IV = %v, want 105", got)
	}
	if got := snapshot(&models.Card{CardType: "ruby", IndividualValue: 90}).IV; got != 90 {
		t.Errorf("snapshot().IV with no EV = %v, want 90", got)
	}
}
