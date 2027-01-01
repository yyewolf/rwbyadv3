package events

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/disgoorg/disgo/events"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/comeback"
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

// What chatting pays: at most once per messageXPInterval per player and
// chatXPDailyCap times a day, the selected card's XP at multiplier
// messageCardXPMultiplier and messagePlayerXP player XP. Chat used to pay
// every second with no cap, which outpaced every capped reward: a card
// went from level 1 to 500 in a day of spam.
const (
	messageXPInterval       = time.Minute
	messageCardXPMultiplier = 3
	messagePlayerXP         = 1
	chatXPDailyCap          = 30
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

// OnInteraction notes the servers where someone uses the bot. An app a user
// installed for themselves also works in servers the bot is not in: those
// are left out.
func OnInteraction(sightings *comeback.Sightings) func(event *events.InteractionCreate) {
	return func(event *events.InteractionCreate) {
		guildID := event.GuildID()
		if guildID == nil {
			return
		}
		if _, member := event.Client().Caches.Guild(*guildID); !member {
			return
		}
		go sightings.Playing(context.Background(), guildID.String())
	}
}

func OnMessage(deps *deps.Deps, sightings *comeback.Sightings) func(event *events.MessageCreate) {
	// The box drops read the guild settings and the grants from the
	// database, announce through the bot's REST client and name /open
	// through the command mentions. A nil client (tests) grants the boxes
	// without announcing them.
	toDrop := drops.Deps{Rand: deps.Rand, DB: deps.DB, CommandMention: deps.CommandMention}
	if deps.Client != nil {
		toDrop.Discord = deps.Client.Rest
	}

	return func(event *events.MessageCreate) {
		if event.Message.Author.ID == deps.Client.ApplicationID {
			return
		}
		// Only server chat counts: a DM to the bot pays no XP and drops
		// nothing.
		guildID := event.Message.GuildID
		if guildID == nil {
			return
		}

		// Another bot's messages do not make a server alive.
		if !event.Message.Author.Bot {
			sightings.Chatting(guildID.String())
		}

		rateLimiter := getRate(event.Message.Author.ID.String())

		rateLimiter.Do(func() {
			ctx := context.Background()

			currentPlayer, err := deps.DB.LoadPlayer(ctx, event.Message.Author.ID)
			if err != nil || currentPlayer.Suspended(time.Now()) {
				return
			}
			go sightings.Playing(ctx, guildID.String())

			// Box drops roll on their own, slower throttle and have their
			// own daily cap.
			getDropRate(currentPlayer.ID).Do(func() {
				go drops.MaybeDrop(ctx, toDrop, currentPlayer.ID, guildID.String(), event.Message.ChannelID.String())
			})

			paid, err := payChatXP(ctx, deps.DB, deps.Rand, currentPlayer.ID, time.Now())
			if err != nil {
				slog.Error("could not pay chat xp", "err", err, "user_id", currentPlayer.ID)
			} else if paid.paid {
				if paid.cardLevelUp {
					notifications.DispatchCardLevelUp(deps.Jobs, paid.player, paid.card)
				}
				if paid.playerLevelUp {
					notifications.DispatchPlayerLevelUp(deps.Jobs, paid.player, paid.levelBefore)
				}
				slog.Debug("chat xp paid",
					"user_id", currentPlayer.ID,
					"xp", paid.xp,
					"card", paid.card.ID,
					"cardlevel", paid.card.Level,
				)
			}

			// A busy server may spawn an arena from this message's
			// activity; the check is cheap, the spawn happens on its own.
			go deps.Arenas.MaybeSpawn(ctx, guildID.String(), event.Message.ChannelID.String())
		})
	}
}

// chatXP is what one paid message changed, for the notifications sent after
// the transaction commits.
type chatXP struct {
	paid          bool
	player        *models.Player
	card          *models.Card
	xp            int64
	cardLevelUp   bool
	playerLevelUp bool
	levelBefore   int64
}

// payChatXP pays one message's XP to the player's selected card and the
// player, unless they reached chatXPDailyCap today or have no card
// selected. The limit, player and card rows are held, so a duel or mission
// paying the same card at the same time cannot overwrite this grant, nor
// this one theirs.
func payChatXP(ctx context.Context, db *models.DB, r lootkit.Source, playerID string, now time.Time) (chatXP, error) {
	var out chatXP
	err := db.Tx(ctx, func(tx *models.DB) error {
		limits, err := tx.LockLimits(ctx, playerID)
		if err != nil {
			return err
		}
		if limits.ChatXPRewardedToday >= chatXPDailyCap {
			return nil
		}

		player, err := tx.Players.
			Where(ant.Eq(&models.Players.ID, playerID)).
			ForUpdate().
			Single(ctx)
		if err != nil {
			return err
		}
		if player.SelectedCardID == nil {
			return nil
		}
		card, err := tx.Cards.
			Where(ant.Eq(&models.Cards.ID, *player.SelectedCardID)).
			ForUpdate().
			Single(ctx)
		if models.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if card.PlayerID != player.ID {
			return nil
		}

		out.xp = card.GetXPReward(r, messageCardXPMultiplier, player.XPBoostActive(now))
		out.cardLevelUp = card.GiveXP(out.xp)
		if _, err := tx.Cards.UpdateMany(ctx, []*models.Card{card},
			ant.F(&models.Cards.ExperiencePoints),
			ant.F(&models.Cards.ExperiencePointsThreshold),
			ant.F(&models.Cards.Level),
		); err != nil {
			return err
		}

		out.levelBefore = player.Level
		out.playerLevelUp = player.GiveXP(messagePlayerXP)
		if _, err := tx.Players.UpdateMany(ctx, []*models.Player{player},
			ant.F(&models.Players.ExperiencePoints),
			ant.F(&models.Players.ExperiencePointsThreshold),
			ant.F(&models.Players.Level),
		); err != nil {
			return err
		}

		limits.ChatXPRewardedToday++
		if _, err := tx.PlayerLimits.UpdateMany(ctx, []*models.PlayerLimit{limits},
			ant.F(&models.PlayerLimits.ChatXPRewardedToday),
		); err != nil {
			return err
		}

		out.paid, out.player, out.card = true, player, card
		return nil
	})
	if err != nil {
		return chatXP{}, err
	}
	return out, nil
}
