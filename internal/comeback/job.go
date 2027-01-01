package comeback

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// JobArgs posts to the next server.
type JobArgs struct{}

func (JobArgs) Kind() string { return "comeback" }

// InsertOpts never retries: the next run picks up where this one stopped.
func (JobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1}
}

// Sender posts a message to a channel. The bot's REST client is one.
type Sender interface {
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// JobWorker answers JobArgs.
type JobWorker struct {
	river.WorkerDefaults[JobArgs]
	DB      *models.DB
	Discord Sender
	Guilds  cache.GuildCache
	// Sightings tells the servers people talk in.
	Sightings *Sightings
	// Total is how many servers may get the post overall. Zero posts
	// nothing.
	Total int
}

func (w *JobWorker) Work(ctx context.Context, _ *river.Job[JobArgs]) error {
	// Discord sends the servers one by one after a connect: until all are
	// here, a missing one may just be late.
	if w.Guilds.UnreadyGuildsLen() > 0 || w.Guilds.GuildsLen() == 0 {
		return nil
	}

	rows, err := w.DB.ComebackGuilds.All(ctx)
	if err != nil {
		return err
	}
	known := make(map[string]*models.ComebackGuild, len(rows))
	posted, left, woke := 0, 0, 0
	for _, row := range rows {
		known[row.GuildID] = row
		if row.PostedAt == nil || row.Refused {
			continue
		}
		posted++
		if row.PlayingSince != nil {
			woke++
		}
		if row.LeftAt == nil && w.gone(row.GuildID) {
			now := time.Now()
			if _, err := w.DB.ComebackGuilds.Where(ant.Eq(&models.ComebackGuilds.GuildID, row.GuildID)).
				Update(ctx, ant.Set(&models.ComebackGuilds.LeftAt, &now)); err != nil {
				return err
			}
			row.LeftAt = &now
		}
		if row.LeftAt != nil {
			left++
		}
	}
	if posted > 0 {
		slog.Info("comeback posts", "posted", posted, "total", w.Total, "playing", woke, "left", left)
	}
	if posted >= w.Total {
		return nil
	}

	next, err := w.candidates(ctx, known)
	if err != nil {
		return err
	}
	for _, g := range next[:min(len(next), refusalsPerRun)] {
		refused, err := w.post(ctx, g)
		if err != nil || !refused {
			return err
		}
	}
	return nil
}

// gone reports whether the bot left the server, as opposed to the server
// being down.
func (w *JobWorker) gone(guildID string) bool {
	id, err := snowflake.Parse(guildID)
	if err != nil {
		return false
	}
	_, here := w.Guilds.Guild(id)
	return !here && !w.Guilds.IsGuildUnavailable(id)
}

// candidates are the servers that may get the post, those where
// people talk first. It goes to the channel the server picked for Discord's own
// notices: a server without one gets nothing, guessing a chat channel would
// be in the way.
func (w *JobWorker) candidates(ctx context.Context, known map[string]*models.ComebackGuild) ([]discord.CacheGuild, error) {
	// What players did before the sightings were recorded.
	active, err := ant.Raw[struct{ GuildID string }](w.DB, `
	SELECT guild_id FROM guild_settings
	UNION SELECT guild_id FROM dungeons
	UNION SELECT guild_id FROM auctions WHERE guild_id IS NOT NULL`).All(ctx)
	if err != nil {
		return nil, err
	}
	playing := make(map[string]bool, len(active))
	for _, a := range active {
		playing[a.GuildID] = true
	}

	var out []discord.CacheGuild
	for g := range w.Guilds.Guilds() {
		id := g.ID.String()
		row := known[id]
		if g.SystemChannelID == nil || !g.JoinedAt.Before(launch) || w.Guilds.IsGuildUnavailable(g.ID) || playing[id] ||
			row != nil && (row.PostedAt != nil || row.PlayingSince != nil) {
			continue
		}
		out = append(out, g)
	}
	rank := func(g discord.CacheGuild) int {
		if w.Sightings.isChatting(g.ID.String()) {
			return 0
		}
		return 1
	}
	slices.SortFunc(out, func(a, b discord.CacheGuild) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// post sends the message to one server and reports whether the server
// refused it. The server is claimed first: a crash or a timeout can lose a
// post, never send it twice.
func (w *JobWorker) post(ctx context.Context, g discord.CacheGuild) (refused bool, err error) {
	id := g.ID.String()
	if err := ensure(ctx, w.DB, id); err != nil {
		return false, err
	}
	now := time.Now()
	claimed, err := w.DB.ComebackGuilds.
		Where(
			ant.Eq(&models.ComebackGuilds.GuildID, id),
			ant.IsNull(&models.ComebackGuilds.PostedAt),
			ant.IsNull(&models.ComebackGuilds.PlayingSince),
		).
		Update(ctx, ant.Set(&models.ComebackGuilds.PostedAt, &now))
	if err != nil || claimed == 0 {
		return false, err
	}

	row := w.DB.ComebackGuilds.Where(ant.Eq(&models.ComebackGuilds.GuildID, id))
	msg, err := w.Discord.CreateMessage(*g.SystemChannelID, Message(), rest.WithCtx(ctx))
	if rest.IsJSONErrorCode(err,
		rest.JSONErrorCodeMissingAccess,
		rest.JSONErrorCodeLackPermissionsToPerformAction,
		rest.JSONErrorCodeUnknownChannel,
	) {
		_, err = row.Update(ctx, ant.Set(&models.ComebackGuilds.Refused, true))
		return true, err
	}
	if err != nil {
		return false, err
	}

	// Kept so the posts can be found and deleted if they turn out unwelcome.
	channelID, messageID := g.SystemChannelID.String(), msg.ID.String()
	_, err = row.Update(ctx,
		ant.Set(&models.ComebackGuilds.ChannelID, &channelID),
		ant.Set(&models.ComebackGuilds.MessageID, &messageID),
	)
	return false, err
}
