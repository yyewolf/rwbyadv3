package events

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/disgoorg/disgo/events"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/drops"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"golang.org/x/time/rate"
)

const (
	rateCacheTTL        = 5 * time.Minute
	rateCacheSweepEvery = 10 * time.Minute
)

// What chatting pays: at most once per messageXPInterval per player, the
// selected card's XP at multiplier messageCardXPMultiplier and
// messagePlayerXP player XP.
const (
	messageXPInterval       = time.Second
	messageCardXPMultiplier = 3
	messagePlayerXP         = 1
)

// dropRollInterval is how often a player's chatting rolls for a box drop.
const dropRollInterval = 30 * time.Second

type rateCacheEntry struct {
	v   *rate.Sometimes
	exp time.Time
}

// throttle lets each player through at most once per interval.
type throttle struct {
	interval time.Duration

	cache sync.Map // string -> rateCacheEntry
	mu    sync.Mutex
	sweep time.Time
}

var (
	xpRates   = &throttle{interval: messageXPInterval}
	dropRates = &throttle{interval: dropRollInterval}
)

func getRate(userId string) *rate.Sometimes     { return xpRates.get(userId) }
func getDropRate(userId string) *rate.Sometimes { return dropRates.get(userId) }

func (t *throttle) get(userId string) *rate.Sometimes {
	now := time.Now()
	if v, ok := t.cache.Load(userId); ok {
		entry := v.(rateCacheEntry)
		if now.Before(entry.exp) {
			return entry.v
		}
		t.cache.Delete(userId) // expired
	}
	r := &rate.Sometimes{
		Interval: t.interval,
	}
	t.cache.Store(userId, rateCacheEntry{v: r, exp: now.Add(rateCacheTTL)})
	t.sweepExpired(now)
	return r
}

// sweepExpired lazily drops expired entries at most once per
// rateCacheSweepEvery, mirroring go-cache's former janitor cadence.
func (t *throttle) sweepExpired(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Sub(t.sweep) < rateCacheSweepEvery {
		return
	}
	t.sweep = now
	t.cache.Range(func(key, value any) bool {
		if now.After(value.(rateCacheEntry).exp) {
			t.cache.Delete(key)
		}
		return true
	})
}

func OnMessage(deps *deps.Deps) func(event *events.MessageCreate) {
	return func(event *events.MessageCreate) {
		if event.Message.Author.ID == deps.Client.ApplicationID {
			return
		}

		rateLimiter := getRate(event.Message.Author.ID.String())

		rateLimiter.Do(func() {
			ctx := context.Background()

			currentPlayer, err := deps.DB.LoadPlayer(ctx, event.Message.Author.ID, models.WithSelectedCard)
			if err != nil {
				return
			}

			// Box drops need no selected card, and roll on their own, slower
			// throttle. DMs never drop.
			if guildID := event.Message.GuildID; guildID != nil {
				getDropRate(currentPlayer.ID).Do(func() {
					go drops.MaybeDrop(ctx, deps, currentPlayer.ID, guildID.String(), event.Message.ChannelID.String())
				})
			}

			if currentPlayer.SelectedCard == nil {
				// Don't do XP cause no cards are selected
				return
			}

			db := deps.DB
			card := currentPlayer.SelectedCard

			experience := card.GetXPReward(messageCardXPMultiplier, currentPlayer.XPBoostActive(time.Now()))
			cardLevelUp := card.GiveXP(experience)

			_, err = db.Cards.UpdateMany(ctx, []*models.Card{card},
				ant.F(&models.Cards.ExperiencePoints),
				ant.F(&models.Cards.ExperiencePointsThreshold),
				ant.F(&models.Cards.Level),
			)
			if err != nil {
				slog.Error("could not save card xp", "err", err, "card_id", card.ID)
				return
			}

			if cardLevelUp {
				notifications.DispatchCardLevelUp(deps, currentPlayer, card)
			}

			levelBefore := currentPlayer.Level
			playerLevelUp := currentPlayer.GiveXP(messagePlayerXP)

			_, err = db.Players.UpdateMany(ctx, []*models.Player{currentPlayer},
				ant.F(&models.Players.ExperiencePoints),
				ant.F(&models.Players.ExperiencePointsThreshold),
				ant.F(&models.Players.Level),
			)
			if err != nil {
				slog.Error("could not save player xp", "err", err, "user_id", currentPlayer.ID)
				return
			}

			if playerLevelUp {
				notifications.DispatchPlayerLevelUp(deps, currentPlayer, levelBefore)
			}

			// A busy server may spawn an arena from this message's
			// activity; the check is cheap, the spawn happens on its own.
			if guildID := event.Message.GuildID; guildID != nil {
				go arenas.MaybeSpawn(ctx, deps, guildID.String(), event.Message.ChannelID.String())
			}

			// add debug log
			slog.Debug("semi-passive xp gain",
				"user_id", event.Message.Author.ID,
				"xp", experience,
				"level", currentPlayer.Level,
				"card", currentPlayer.SelectedCard.ID,
				"cardxp", currentPlayer.SelectedCard.ExperiencePoints,
				"cardlevel", currentPlayer.SelectedCard.Level,
			)
		})
	}
}
