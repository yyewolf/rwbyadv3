package pve

import (
	"context"
	"errors"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// ErrNoGrimm is returned when the cards hold no Grimm to fight.
var ErrNoGrimm = errors.New("pve: no Grimm roam the world yet")

// Friendly maps engine errors to short user-facing messages, empty when the
// error should bubble to the generic handler.
func Friendly(err error) string {
	switch {
	case errors.Is(err, ErrWrongPlayer):
		return "This fight is not yours."
	case errors.Is(err, ErrNotOpen):
		// StartSolo resumes a solo fight, so this only reaches a player who
		// is fighting an arena boss.
		return "Finish your arena fight first."
	case errors.Is(err, ErrNoGrimm):
		return "No Grimm to fight right now."
	case errors.Is(err, ErrNoSelectedCard):
		return "Select a card with /select first."
	case errors.Is(err, ErrCardUnavailable):
		return "Your selected card is on a mission, listed or gone."
	case errors.Is(err, models.ErrNoPlayer):
		return "You cannot use this yet."
	}

	msg := err.Error()
	switch {
	case strings.Contains(msg, "that turn already happened"):
		return "That turn already happened."
	case strings.Contains(msg, "that move is no longer available"):
		return "That move is no longer available."
	case strings.Contains(msg, "the fight is over"):
		return "This fight is over."
	case strings.Contains(msg, "no longer exists"):
		return "This fight is no longer available."
	}
	return ""
}

// randomGrimm is a grimm card's id, picked uniformly from r. The ids are
// sorted so a seeded source picks the same Grimm every time.
func randomGrimm(r lootkit.Source) (string, bool) {
	var ids []string
	for id, def := range cards.Cards {
		if def.Type == cards.CardTypeGrimm {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", false
	}
	sort.Strings(ids)
	return ids[lootkit.Uniform(0, len(ids)-1).Int(r)], true
}

// StartSolo returns the player's active solo fight when one exists, else
// starts one against a random Grimm at a level near the selected card's.
// Fights of other kinds, such as arenas, are not solo fights: Start still
// refuses while one is active, and a solo fight that appeared in the
// meantime resumes instead.
func (e *Engine) StartSolo(ctx context.Context, playerID string) (f *models.PveFight, resumed bool, err error) {
	f, err = e.OpenSolo(ctx, playerID)
	if err != nil {
		return nil, false, err
	}
	if f != nil {
		return f, true, nil
	}

	player, err := e.deps.DB.Players.
		Where(ant.Eq(&models.Players.ID, playerID)).
		IncludeOne(&models.Players.SelectedCard).
		Single(ctx)
	// A user who never ran /begin reads as ErrNoPlayer, so Friendly answers
	// them like every other command does.
	if models.IsNotFound(err) {
		return nil, false, models.ErrNoPlayer
	}
	if err != nil {
		return nil, false, err
	}
	if player.SelectedCard == nil {
		return nil, false, ErrNoSelectedCard
	}

	grimmType, ok := randomGrimm(e.deps.Rand)
	if !ok {
		return nil, false, ErrNoGrimm
	}
	// The Grimm fights near the card's level.
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	level := GrimmLevel(player.SelectedCard.Level, rng)

	f, err = e.Start(ctx, playerID, models.PveKindSolo, nil, grimmType, level)
	if err == nil {
		return f, false, nil
	}
	if !errors.Is(err, ErrNotOpen) {
		return nil, false, err
	}

	// Start locks the player's row, so it saw a fight the open check above
	// missed: resume it when it is a solo fight, refuse otherwise.
	f, err = e.OpenSolo(ctx, playerID)
	if err != nil {
		return nil, false, err
	}
	if f != nil {
		return f, true, nil
	}
	return nil, false, ErrNotOpen
}

// OpenSolo finds a player's active solo fight, nil when they have none.
// Arena fights never come back here: their rows belong to the arena, which
// ends them itself.
func (e *Engine) OpenSolo(ctx context.Context, playerID string) (*models.PveFight, error) {
	return openSoloInTx(ctx, e.deps.DB, playerID)
}
