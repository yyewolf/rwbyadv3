// Package onboarding creates new players. The /begin command and the
// Activity's welcome screen both start an adventure through Begin, so a
// player gets the same starter rows, ledger events and veteran claim
// wherever they first show up.
package onboarding

import (
	"context"
	"errors"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

// Where a player started, recorded on their player.joined event so the
// onboarding funnel can tell the two doors apart.
const (
	ViaCommand  = "command"
	ViaActivity = "activity"
)

// ErrExists says the Discord user already has a player.
var ErrExists = errors.New("onboarding: the player already exists")

// Result is what Begin created: the player, and the veteran welcome-back
// pack it claimed, nil when the player is not a veteran.
type Result struct {
	Player *models.Player
	Claim  *veterans.Claimed
}

// Begin creates the player for a Discord user with everything a new player
// starts with; via says where they started (ViaCommand, ViaActivity). It
// returns ErrExists when the user already has one, also when a second start
// raced this one and won.
func Begin(ctx context.Context, db *models.DB, playerID, username, via string, cs map[string]*cards.Card, now time.Time) (*Result, error) {
	if _, err := db.Players.Find(ctx, playerID); err == nil {
		return nil, ErrExists
	} else if !models.IsNotFound(err) {
		return nil, err
	}

	st := newStarter(playerID, username)
	st.via = via
	claim, err := createPlayerTx(ctx, db, st, cs, now)
	if err != nil {
		// Two starts at once (the command and the Activity): the loser's
		// insert fails on the primary key, which is the same answer as
		// the check above.
		if _, findErr := db.Players.Find(ctx, playerID); findErr == nil {
			return nil, ErrExists
		}
		return nil, err
	}
	return &Result{Player: st.player, Claim: claim}, nil
}

// starter is everything Begin creates for a new player.
type starter struct {
	player *models.Player
	star   *models.GithubStar
	daily  *models.Daily
	limits *models.PlayerLimit
	boxes  []*models.LootBox

	// via is where the player started; empty records no door.
	via string
}

// newStarter builds a new player's rows: the player, a full set of
// dungeons and one free classic box, so a new player can open a card
// right away.
func newStarter(playerID, username string) starter {
	player := models.NewPlayer(playerID, username)
	player.ExperiencePointsThreshold = player.GetNextLevelXP()
	return starter{
		player: player,
		star:   &models.GithubStar{PlayerID: playerID},
		daily:  &models.Daily{PlayerID: playerID},
		limits: &models.PlayerLimit{PlayerID: playerID, DungeonsLeft: models.MaxDungeons},
		boxes:  []*models.LootBox{{PlayerID: playerID, Type: models.LootBoxClassic}},
	}
}

// createPlayerTx inserts everything a new player starts with, then claims
// any veteran welcome-back pack waiting for their Discord id, in one
// transaction. It returns the claim, nil when the player is not a veteran.
func createPlayerTx(ctx context.Context, db *models.DB, st starter, cs map[string]*cards.Card, now time.Time) (*veterans.Claimed, error) {
	var claim *veterans.Claimed
	err := db.Tx(ctx, func(tx *models.DB) error {
		if err := tx.Players.Insert(ctx, st.player); err != nil {
			return err
		}
		// The starting liens are a balance like any other: the row the
		// supply rule needs is recorded in the same transaction, and a
		// non-zero starting dust would get its own. player.joined opens
		// the player's timeline.
		joined := ledger.Event{
			Kind:     ledger.KindPlayerJoined,
			Source:   ledger.SourceBegin,
			PlayerID: st.player.ID,
		}
		if st.via != "" {
			joined.Data = map[string]any{"via": st.via}
		}
		evs := []ledger.Event{joined, {
			Kind:       ledger.KindLiensChange,
			Source:     ledger.SourceBegin,
			PlayerID:   st.player.ID,
			LiensDelta: st.player.Liens,
		}}
		if st.player.Dust != 0 {
			evs = append(evs, ledger.Event{
				Kind:      ledger.KindDustChange,
				Source:    ledger.SourceBegin,
				PlayerID:  st.player.ID,
				DustDelta: st.player.Dust,
			})
		}
		if err := ledger.Record(ctx, tx, evs...); err != nil {
			return err
		}
		if err := tx.GithubStars.Insert(ctx, st.star); err != nil {
			return err
		}
		if err := tx.Dailies.Insert(ctx, st.daily); err != nil {
			return err
		}
		if err := tx.PlayerLimits.Insert(ctx, st.limits); err != nil {
			return err
		}
		if err := tx.LootBoxes.Insert(ctx, st.boxes...); err != nil {
			return err
		}
		boxEvents := make([]ledger.Event, 0, len(st.boxes))
		for _, b := range st.boxes {
			boxEvents = append(boxEvents, ledger.Event{
				Kind:     ledger.KindBoxGiven,
				Source:   ledger.SourceBegin,
				PlayerID: st.player.ID,
				Data:     map[string]any{"box": string(b.Type)},
			})
		}
		if err := ledger.Record(ctx, tx, boxEvents...); err != nil {
			return err
		}

		var err error
		claim, err = veterans.Claim(ctx, tx, st.player.ID, cs, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return claim, nil
}
