package topgg

import (
	"context"
	"errors"
	"log/slog"

	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	sdk "github.com/top-gg-community/go-sdk"
)

// shards is how many gateway connections the bot opens: it does not shard.
const shards = 1

// MetricsArgs posts the bot's server count to top.gg.
type MetricsArgs struct{}

func (MetricsArgs) Kind() string { return "topgg_metrics" }

// InsertOpts gives up after a few tries: the next run posts fresher numbers.
func (MetricsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3}
}

// MetricsWorker answers MetricsArgs.
type MetricsWorker struct {
	river.WorkerDefaults[MetricsArgs]
	Client *Client
	Guilds cache.GuildCache
}

func (w *MetricsWorker) Work(ctx context.Context, _ *river.Job[MetricsArgs]) error {
	servers := serverCount(w.Guilds)
	err := w.Client.PostMetrics(ctx, servers, shards)
	if errors.Is(err, sdk.ErrUnauthorizedRequest) {
		slog.Error("top.gg refused the token, check TOPGG_TOKEN", "err", err)
		return river.JobCancel(err)
	}
	if err != nil {
		return err
	}

	slog.Debug("posted metrics to top.gg", "servers", servers)
	return nil
}

// serverCount is how many servers the bot is in. Discord sends them one by
// one after a connect and takes them back during an outage, so the cache
// alone would report a drop on every restart: the ones still on their way or
// down count too, once each.
func serverCount(guilds cache.GuildCache) int {
	ids := make(map[snowflake.ID]struct{}, guilds.GuildsLen())
	for g := range guilds.Guilds() {
		ids[g.ID] = struct{}{}
	}
	for _, id := range guilds.UnreadyGuildIDs() {
		ids[id] = struct{}{}
	}
	for _, id := range guilds.UnavailableGuildIDs() {
		ids[id] = struct{}{}
	}
	return len(ids)
}
