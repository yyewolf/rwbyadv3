package arenas

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/pve"
)

// depsRef is the app deps Install received; the debounced message refresh
// reads the arena row through it.
var depsRef *deps.Deps

// Spawn spawns an arena when the toggle and the cooldown allow it; the
// caller has rolled the spawn chance. The
// fallback channel is where the message goes when the server set no
// notification channel. It returns nil when this activity must not spawn.
func Spawn(ctx context.Context, d *deps.Deps, guildID, fallbackChannelID string) (*models.Arena, error) {
	return spawn(ctx, d, guildID, fallbackChannelID, false)
}

// SpawnForced spawns an arena ignoring the toggle and the cooldown, for
// /preprod arena. The fallback channel is where the message goes when the
// server set no notification channel.
func SpawnForced(ctx context.Context, d *deps.Deps, guildID, fallbackChannelID string) (*models.Arena, error) {
	return spawn(ctx, d, guildID, fallbackChannelID, true)
}

// spawn inserts the arena under the guild setting's row lock, then posts
// its message and schedules the deadline job. The message post runs outside
// the transaction: a failed post keeps the arena row, which the deadline
// worker still ends.
func spawn(ctx context.Context, d *deps.Deps, guildID, fallbackChannelID string, force bool) (*models.Arena, error) {
	now := time.Now()

	var (
		arena     *models.Arena
		channelID = fallbackChannelID
	)
	err := d.DB.Tx(ctx, func(tx *models.DB) error {
		setting, err := lockGuildSetting(ctx, tx, guildID)
		if err != nil {
			return err
		}

		// MaybeSpawn already rolled: under the lock, only the toggle and
		// the cooldown are checked again.
		if !force && !ShouldSpawn(setting, now, 0) {
			return nil
		}

		setting.LastArenaAt = &now
		if _, err := tx.GuildSettings.UpdateMany(ctx, []*models.GuildSetting{setting},
			ant.F(&models.GuildSettings.LastArenaAt),
		); err != nil {
			return err
		}

		bossType, ok := pickBoss()
		if !ok {
			return errors.New("arenas: no Grimm to spawn")
		}

		if setting.NotificationChannelID != nil && *setting.NotificationChannelID != "" {
			channelID = *setting.NotificationChannelID
		}

		arena = &models.Arena{
			GuildID:     guildID,
			ChannelID:   channelID,
			BossType:    bossType,
			BossLevel:   BossLevel,
			MaxHealth:   MaxHealth(ExpectedPlayers),
			DamageDealt: 0,
			Status:      models.ArenaActive,
			EndsAt:      now.Add(Duration),
		}
		return tx.Arenas.Insert(ctx, arena)
	})
	if err != nil || arena == nil {
		return nil, err
	}

	postArenaMessage(ctx, d, arena, channelID)
	scheduleDeadline(ctx, d, arena)

	return arena, nil
}

// lockGuildSetting loads a guild's setting row and holds it, creating the
// row when missing: a server with no row yet still gets its cooldown and
// toggle stored.
func lockGuildSetting(ctx context.Context, tx *models.DB, guildID string) (*models.GuildSetting, error) {
	setting, err := tx.GuildSettings.
		Where(ant.Eq(&models.GuildSettings.GuildID, guildID)).
		ForUpdate().
		Single(ctx)
	if err == nil {
		return setting, nil
	}
	if !models.IsNotFound(err) {
		return nil, err
	}

	// A concurrent creator may have made the row: keep theirs.
	if _, err := tx.GuildSettings.Upsert(ctx,
		models.DefaultGuildSetting(guildID),
		ant.OnConflict(&models.GuildSettings.GuildID).DoNothing(),
	); err != nil {
		return nil, err
	}
	return tx.GuildSettings.
		Where(ant.Eq(&models.GuildSettings.GuildID, guildID)).
		ForUpdate().
		Single(ctx)
}

// postArenaMessage posts the arena's public message in the channel, when
// the app has a Discord client, and records its message id.
func postArenaMessage(ctx context.Context, d *deps.Deps, a *models.Arena, channelID string) {
	if d.Client == nil {
		return
	}

	ch, err := snowflake.Parse(channelID)
	if err != nil {
		slog.Error("could not parse the arena channel", "err", err, "channel_id", channelID)
		return
	}

	embed, file := arenaEmbed(a, true)
	create := discord.NewMessageCreate().
		AddEmbeds(embed).
		AddComponents(JoinRow(a))
	if file != nil {
		create = create.AddFiles(file)
	}

	msg, err := d.Client.Rest.CreateMessage(ch, create)
	if err != nil {
		slog.Error("could not post the arena message", "err", err, "arena_id", a.ID)
		return
	}

	if _, err := d.DB.Arenas.
		Where(ant.Eq(&models.Arenas.ID, a.ID)).
		Update(ctx, ant.Set(&models.Arenas.MessageID, msg.ID.String())); err != nil {
		slog.Error("could not record the arena message", "err", err, "arena_id", a.ID)
	}
}

// scheduleDeadline queues the River job that ends the arena, unique by
// args, so a restart never doubles it.
func scheduleDeadline(ctx context.Context, d *deps.Deps, a *models.Arena) {
	_, err := d.Jobs.Insert(ctx, ArenaDeadlineArgs{ArenaID: a.ID}, &river.InsertOpts{
		ScheduledAt: a.EndsAt,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	})
	if err != nil {
		slog.Error("could not schedule the arena deadline", "err", err, "arena_id", a.ID)
	}
}

// Join starts a player's personal fight against an arena's boss: the arena
// must still run, and a player joins once per arena. The returned fight is
// played like a solo fight; its turns feed the shared pool.
func Join(ctx context.Context, d *deps.Deps, arenaID uuid.UUID, playerID string) (*models.PveFight, error) {
	e := pve.Current()
	if e == nil {
		return nil, ErrNotReady
	}

	a, err := d.DB.Arenas.Find(ctx, arenaID)
	if err != nil {
		return nil, err
	}
	if a.Status != models.ArenaActive || time.Now().After(a.EndsAt) {
		return nil, ErrArenaOver
	}

	joined, err := d.DB.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arenaID), ant.Eq(&models.PveFights.PlayerID, playerID)).
		First(ctx)
	if err != nil && !models.IsNotFound(err) {
		return nil, err
	}
	if joined != nil {
		return nil, ErrAlreadyJoined
	}

	return e.Start(ctx, playerID, models.PveKindArena, a, a.BossType, a.BossLevel)
}
