package arenas

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Spawn spawns an arena when the toggle and the cooldown allow it; the
// caller has rolled the spawn chance. The
// fallback channel is where the message goes when the server set no
// notification channel. It returns nil when this activity must not spawn.
func (s *Service) Spawn(ctx context.Context, guildID, fallbackChannelID string) (*models.Arena, error) {
	return s.spawn(ctx, guildID, fallbackChannelID, false)
}

// SpawnForced spawns an arena ignoring the toggle and the cooldown, for
// /preprod arena. The fallback channel is where the message goes when the
// server set no notification channel.
func (s *Service) SpawnForced(ctx context.Context, guildID, fallbackChannelID string) (*models.Arena, error) {
	return s.spawn(ctx, guildID, fallbackChannelID, true)
}

// spawn inserts the arena under the guild setting's row lock, then posts
// its message and schedules the deadline job. The message post runs outside
// the transaction: a failed post keeps the arena row, which the deadline
// worker still ends.
func (s *Service) spawn(ctx context.Context, guildID, fallbackChannelID string, force bool) (*models.Arena, error) {
	now := time.Now()

	var (
		arena     *models.Arena
		channelID = fallbackChannelID
	)
	err := s.deps.DB.Tx(ctx, func(tx *models.DB) error {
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

		bossType, ok := pickBoss(s.deps.Rand)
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
			MaxHealth:   MaxHealth(),
			DamageDealt: 0,
			Status:      models.ArenaActive,
			EndsAt:      now.Add(Duration),
		}
		return tx.Arenas.Insert(ctx, arena)
	})
	if err != nil || arena == nil {
		return nil, err
	}

	postArenaMessage(ctx, s, arena, channelID)
	scheduleDeadline(ctx, s, arena)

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
// the service has a Discord client, and records its message id.
func postArenaMessage(ctx context.Context, s *Service, a *models.Arena, channelID string) {
	if s.deps.Discord == nil {
		return
	}

	ch, err := snowflake.Parse(channelID)
	if err != nil {
		slog.Error("could not parse the arena channel", "err", err, "channel_id", channelID)
		return
	}

	embed, file := arenaEmbed(a, true)
	create := embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(embed).
		AddComponents(JoinRow(a)))
	if file != nil {
		create = create.AddFiles(file)
	}

	msg, err := s.deps.Discord.CreateMessage(ch, create)
	if err != nil {
		slog.Error("could not post the arena message", "err", err, "arena_id", a.ID)
		return
	}

	if _, err := s.deps.DB.Arenas.
		Where(ant.Eq(&models.Arenas.ID, a.ID)).
		Update(ctx, ant.Set(&models.Arenas.MessageID, msg.ID.String())); err != nil {
		slog.Error("could not record the arena message", "err", err, "arena_id", a.ID)
	}
}

// scheduleDeadline queues the River job that ends the arena, unique by
// args, so a restart never doubles it.
func scheduleDeadline(ctx context.Context, s *Service, a *models.Arena) {
	_, err := s.deps.Jobs.Insert(ctx, ArenaDeadlineArgs{ArenaID: a.ID}, &river.InsertOpts{
		ScheduledAt: a.EndsAt,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	})
	if err != nil {
		slog.Error("could not schedule the arena deadline", "err", err, "arena_id", a.ID)
	}
}
