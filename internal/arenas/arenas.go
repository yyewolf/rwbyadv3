// Package arenas runs server raids against one shared Grimm boss on top of
// the PvE fights: a boss appears in an active server, players join with
// their selected card, and every resolved turn adds its boss damage to one
// shared health pool until it empties or the deadline passes.
package arenas

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
	"github.com/yyewolf/rwbyadv3/internal/stats"
)

const (
	// Duration is how long an arena runs before the deadline ends it.
	Duration = 15 * time.Minute
	// Cooldown is the quiet time between two arenas in one server.
	Cooldown = 5 * time.Hour
	// SpawnChancePct is the chance a guild message activity spawns an
	// arena, in percent.
	SpawnChancePct = 2
	// BossLevel is the level of the boss Grimm.
	BossLevel = 20
	// MinSharePct is the smallest share of the pool that earns loot.
	MinSharePct = 2

	// PoolBase is the boss health an arena's pool starts with, before any
	// player has dealt damage: the Activity's damage scale.
	PoolBase = 9000
	// PoolPerPlayer is how much the pool grows the first time a player
	// deals damage.
	PoolPerPlayer = 5000
)

var (
	// ErrArenaOver is returned when joining an arena that already ended.
	ErrArenaOver = errors.New("arenas: the arena is over")
	// ErrAlreadyJoined is returned when a player joins an arena twice.
	ErrAlreadyJoined = errors.New("arenas: you already joined this arena")
	// ErrNotReady is returned when the app runs without the PvE engine.
	ErrNotReady = errors.New("arenas: the fights are not ready yet")
)

// MaxHealth is the shared pool an arena starts with.
func MaxHealth() int {
	return PoolBase
}

// ShouldSpawn says whether a message activity may spawn an arena: the
// toggle on, the cooldown over, and the roll under the spawn chance. roll
// is a uniform number in [0, 100).
func ShouldSpawn(s *models.GuildSetting, now time.Time, roll int) bool {
	if !s.ArenasEnabled {
		return false
	}
	if s.LastArenaAt != nil && now.Sub(*s.LastArenaAt) < Cooldown {
		return false
	}
	return roll < SpawnChancePct
}

// Share is one participant's loot share of a won arena.
type Share struct {
	PlayerID string
	Damage   int
	Liens    int64
	Top      bool
}

// Shares turns arena fights into loot shares: one per participant whose
// damage is at least MinSharePct of the pool, biggest first. The share's
// Liens are 100 + share × 1000.
func Shares(fights []*models.PveFight, maxHealth int) []Share {
	if maxHealth <= 0 {
		return nil
	}

	damage := make(map[string]int)
	var order []string
	for _, f := range fights {
		if f.PlayerID == "" || f.BossDamage <= 0 {
			continue
		}
		if _, ok := damage[f.PlayerID]; !ok {
			order = append(order, f.PlayerID)
		}
		damage[f.PlayerID] += f.BossDamage
	}

	var shares []Share
	for _, id := range order {
		d := damage[id]
		if d*100 < maxHealth*MinSharePct {
			continue
		}
		shares = append(shares, Share{
			PlayerID: id,
			Damage:   d,
			Liens:    100 + int64(d)*1000/int64(maxHealth),
		})
	}

	sort.SliceStable(shares, func(i, j int) bool { return shares[i].Damage > shares[j].Damage })
	for i := range shares {
		shares[i].Top = i == 0
	}
	return shares
}

// Install wires the arenas feature into the running app: it points the PvE
// engine's boss-damage hook at the shared pool and registers the arena
// deadline worker. Call once at startup, before the job client starts.
func Install(d *deps.Deps) {
	depsRef = d
	pve.OnBossDamage = onBossDamage
	registerWorkers(d)
}

// MaybeSpawn rolls for an arena spawn on a guild message activity. Spawn
// re-checks under the guild setting's row lock, so two messages racing
// spawn at most one arena. It runs in a goroutine from the message handler.
func MaybeSpawn(ctx context.Context, d *deps.Deps, guildID, fallbackChannelID string) {
	setting, err := d.DB.GuildSettingFor(ctx, guildID)
	if err != nil {
		slog.Error("could not load the guild setting for an arena spawn", "err", err, "guild_id", guildID)
		return
	}

	if !ShouldSpawn(setting, time.Now(), stats.RandN(0, 100)) {
		return
	}

	if _, err := Spawn(ctx, d, guildID, fallbackChannelID); err != nil {
		slog.Error("could not spawn an arena", "err", err, "guild_id", guildID)
	}
}

// pickBoss is a random Grimm card id, preferring the Limited category half
// the time. v2 has ten Classic and one Limited Grimm, no Rare.
func pickBoss() (string, bool) {
	var all, limited []string
	for id, def := range cards.Cards {
		if def.Type != cards.CardTypeGrimm {
			continue
		}
		all = append(all, id)
		for _, c := range def.Categories {
			if strings.EqualFold(c, "Limited") {
				limited = append(limited, id)
				break
			}
		}
	}

	if len(all) == 0 {
		return "", false
	}
	if len(limited) > 0 && stats.RandN(0, 2) == 0 {
		return limited[stats.RandN(0, len(limited))], true
	}
	return all[stats.RandN(0, len(all))], true
}
