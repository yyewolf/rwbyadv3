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
	hunting, err := s.deps.DB.HuntOn(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	// MaybeSpawn already rolled: under the lock, only the toggle and the
	// cooldown are checked again.
	return s.spawn(ctx, guildID, fallbackChannelID, func(g *models.GuildSetting, now time.Time) bool {
		return ShouldSpawn(g, now, 0, hunting)
	})
}

// SpawnForced spawns an arena ignoring the toggle and the cooldown, for
// /preprod arena. The fallback channel is where the message goes when the
// server set no notification channel.
func (s *Service) SpawnForced(ctx context.Context, guildID, fallbackChannelID string) (*models.Arena, error) {
	return s.spawn(ctx, guildID, fallbackChannelID, func(*models.GuildSetting, time.Time) bool { return true })
}

// Rally spawns an arena in the server's announcement channel whatever the
// cooldown says, for a community hunt. It returns nil in a server with arenas
// off or no channel, and when an arena may still be running there.
func (s *Service) Rally(ctx context.Context, guildID string) (*models.Arena, error) {
	return s.spawn(ctx, guildID, "", func(g *models.GuildSetting, now time.Time) bool {
		return g.ArenasEnabled &&
			g.NotificationChannelID != nil && *g.NotificationChannelID != "" &&
			(g.LastArenaAt == nil || now.Sub(*g.LastArenaAt) >= Duration)
	})
}

// spawn inserts the arena under the guild setting's row lock, then posts
// its message and schedules the deadline job. The message post runs outside
// the transaction: a failed post keeps the arena row, which the deadline
// worker still ends.
func (s *Service) spawn(ctx context.Context, guildID, fallbackChannelID string, allowed func(*models.GuildSetting, time.Time) bool) (*models.Arena, error) {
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

		if !allowed(setting, now) {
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
