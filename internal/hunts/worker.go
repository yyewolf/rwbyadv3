package hunts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/ledger"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/notifications"
	"github.com/yyewolf/rwbyadv3/internal/releases"
)

// TickEvery is how often the open hunt moves on.
const TickEvery = time.Minute

const (
	rallyEvery = 24 * time.Hour
	// finaleBefore the end, bosses appear in every server at once.
	finaleBefore = time.Hour
	// rallyLate is how late a rally may still go out after an outage.
	rallyLate = 30 * time.Minute
)

// WorkerDeps is what the workers read. A nil Discord (tests) posts nothing.
type WorkerDeps struct {
	*Service
	Arenas  *arenas.Service
	Discord Sender
	// Color and Mention dress the announcements.
	Color   int
	Mention func(string) string
}

// Sender posts a message to a channel.
type Sender interface {
	CreateMessage(channelID snowflake.ID, messageCreate discord.MessageCreate, opts ...rest.RequestOpt) (*discord.Message, error)
}

// TickArgs moves the open hunt on.
type TickArgs struct{}

func (TickArgs) Kind() string { return "hunt_tick" }

// PostArgs announces one step of a hunt in one server, once.
type PostArgs struct {
	HuntID  uuid.UUID `json:"hunt_id"`
	GuildID string    `json:"guild_id"`
	Notice  string    `json:"notice"`
	// Goal is the goal a noticeGoal is about, from 0.
	Goal int `json:"goal"`
}

func (PostArgs) Kind() string { return "hunt_post" }

// RallyArgs sends a boss out in one server. Slot tells the rallies apart.
type RallyArgs struct {
	HuntID  uuid.UUID `json:"hunt_id"`
	GuildID string    `json:"guild_id"`
	Slot    int64     `json:"slot"`
}

func (RallyArgs) Kind() string { return "hunt_rally" }

// RewardArgs gives the hunt's fighters a box of the team a goal released.
type RewardArgs struct {
	HuntID uuid.UUID `json:"hunt_id"`
	Goal   int       `json:"goal"`
}

func (RewardArgs) Kind() string { return "hunt_reward" }

type tickWorker struct {
	river.WorkerDefaults[TickArgs]
	d WorkerDeps
}

type postWorker struct {
	river.WorkerDefaults[PostArgs]
	d WorkerDeps
}

type rallyWorker struct {
	river.WorkerDefaults[RallyArgs]
	d WorkerDeps
}

type rewardWorker struct {
	river.WorkerDefaults[RewardArgs]
	d WorkerDeps
}

func (*rewardWorker) Timeout(*river.Job[RewardArgs]) time.Duration { return 30 * time.Minute }

// RegisterWorkers adds the hunt workers. The app schedules TickArgs.
func RegisterWorkers(workers *river.Workers, d WorkerDeps) {
	river.AddWorker(workers, &tickWorker{d: d})
	river.AddWorker(workers, &postWorker{d: d})
	river.AddWorker(workers, &rallyWorker{d: d})
	river.AddWorker(workers, &rewardWorker{d: d})
}

func (w *tickWorker) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	return w.d.Tick(ctx, time.Now())
}

// Tick moves every open hunt as far as now allows.
func (s *Service) Tick(ctx context.Context, now time.Time) error {
	hunts, err := s.DB.Hunts.Where(ant.In(&models.Hunts.Status, open...)).All(ctx)
	if err != nil {
		return err
	}
	for _, h := range hunts {
		if err := s.advance(ctx, h.ID, now); err != nil {
			return fmt.Errorf("hunt %s: %w", h.ID, err)
		}
	}
	return nil
}

// advance moves one hunt under its lock. The jobs are inserted last, so a
// step that fails queues nothing, and they are unique, so one that fails to
// commit is announced once all the same.
func (s *Service) advance(ctx context.Context, id uuid.UUID, now time.Time) error {
	released := false
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		released = false
		h, err := tx.Hunts.Where(ant.Eq(&models.Hunts.ID, id)).ForUpdate().Single(ctx)
		if err != nil {
			return err
		}

		var notices []PostArgs
		var queue []river.InsertManyParams
		say := func(notice string, goal int) {
			notices = append(notices, PostArgs{HuntID: id, Notice: notice, Goal: goal})
		}

		if h.Status == models.HuntScheduled && !now.Before(h.StartsAt) {
			h.Status = models.HuntVoting
			say(noticeVote, 0)
		}
		if h.Status == models.HuntVoting && !now.Before(h.VoteEndsAt) {
			votes, err := tx.HuntVotes.Where(ant.Eq(&models.HuntVotes.HuntID, id)).All(ctx)
			if err != nil {
				return err
			}
			h.Ranking.V = rank(h.Teams.V, tally(votes))[:len(h.Goals.V)]
			h.Status = models.HuntRunning
			say(noticeHunt, 0)
		}

		rallyAt, finale := time.Time{}, false
		if h.Status == models.HuntRunning {
			won, err := wins(ctx, tx, h)
			if err != nil {
				return err
			}
			for h.Reached < len(h.Goals.V) && won >= h.Goals.V[h.Reached] {
				if err := releases.Release(ctx, tx, cards.Cards, h.Ranking.V[h.Reached], now); err != nil {
					return err
				}
				// Every process must know the team before its boxes open.
				queue = append(queue, river.InsertManyParams{
					Args:       RewardArgs{HuntID: id, Goal: h.Reached},
					InsertOpts: uniqueAt(now.Add(releases.Settled)),
				})
				say(noticeGoal, h.Reached)
				h.Reached++
				released = true
			}

			switch {
			case h.Reached == len(h.Goals.V):
				h.Status = models.HuntFinished // the last goal says it
			case !now.Before(h.EndsAt.Add(arenas.Duration)):
				h.Status = models.HuntFinished
				say(noticeEnd, 0)
			default:
				rallyAt, finale = rallyDue(h, now)
			}
		}

		if len(notices) == 0 && rallyAt.IsZero() {
			return nil
		}
		guilds, err := tx.GuildSettings.Where(
			ant.Eq(&models.GuildSettings.HuntAnnouncements, true),
			ant.IsNotNull(&models.GuildSettings.NotificationChannelID),
		).All(ctx)
		if err != nil {
			return err
		}
		for _, g := range guilds {
			if *g.NotificationChannelID == "" {
				continue
			}
			for _, n := range notices {
				n.GuildID = g.GuildID
				// A moment later, once this transaction is in.
				queue = append(queue, river.InsertManyParams{Args: n, InsertOpts: uniqueAt(now.Add(5 * time.Second))})
			}
			if !rallyAt.IsZero() && (finale || g.GuildID == h.HomeGuildID) {
				queue = append(queue, river.InsertManyParams{
					Args:       RallyArgs{HuntID: id, GuildID: g.GuildID, Slot: rallyAt.Unix()},
					InsertOpts: uniqueAt(now.Add(10 * time.Second)),
				})
			}
		}
		if !rallyAt.IsZero() {
			h.RalliedAt = &now
		}

		if err := save(ctx, tx, h); err != nil {
			return err
		}
		if len(queue) == 0 {
			return nil
		}
		_, err = s.Jobs.InsertMany(ctx, queue)
		return err
	})
	if err != nil {
		return err
	}
	if released {
		return releases.Load(ctx, s.DB)
	}
	return nil
}

func uniqueAt(at time.Time) *river.InsertOpts {
	return &river.InsertOpts{ScheduledAt: at, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// rallyDue is the rally to send out now, or zero. The home server gets a boss
// when the hunt opens and every day at that time; the finale, an hour before
// the end, is for every server.
func rallyDue(h *models.Hunt, now time.Time) (slot time.Time, finale bool) {
	if !now.Before(h.EndsAt) || now.Before(h.VoteEndsAt) {
		return time.Time{}, false
	}
	slot = h.VoteEndsAt.Add(now.Sub(h.VoteEndsAt).Truncate(rallyEvery))
	if last := h.EndsAt.Add(-finaleBefore); !now.Before(last) && !last.Before(slot) {
		slot, finale = last, true
	}
	if now.Sub(slot) > rallyLate || (h.RalliedAt != nil && !h.RalliedAt.Before(slot)) {
		return time.Time{}, false
	}
	return slot, finale
}

// Work posts the notice, unless it no longer holds. A server that removed
// the bot or its channel is left alone; anything else is tried again.
func (w *postWorker) Work(ctx context.Context, job *river.Job[PostArgs]) error {
	h, err := w.d.DB.Hunts.Find(ctx, job.Args.HuntID)
	if err != nil {
		return err
	}
	if h.Status == models.HuntCanceled {
		return nil
	}
	st, err := StateOf(ctx, w.d.DB, h)
	if err != nil {
		return err
	}
	msg, due := Notice(st, job.Args.Notice, job.Args.Goal, w.d.Color, w.d.Mention)
	if !due {
		return fmt.Errorf("hunt: %s is not due yet", job.Args.Notice)
	}

	g, err := w.d.DB.GuildSettingFor(ctx, job.Args.GuildID)
	if err != nil {
		return err
	}
	if w.d.Discord == nil || !g.HuntAnnouncements || g.NotificationChannelID == nil {
		return nil
	}
	channel, err := snowflake.Parse(*g.NotificationChannelID)
	if err != nil {
		return river.JobCancel(err)
	}
	_, err = w.d.Discord.CreateMessage(channel, msg, rest.WithCtx(ctx))
	var refused *rest.Error
	if errors.As(err, &refused) && refused.Response != nil &&
		(refused.Response.StatusCode == http.StatusForbidden || refused.Response.StatusCode == http.StatusNotFound) {
		return river.JobCancel(err)
	}
	return err
}

func (w *rallyWorker) Work(ctx context.Context, job *river.Job[RallyArgs]) error {
	on, err := w.d.DB.HuntOn(ctx, time.Now())
	if err != nil || !on || time.Since(time.Unix(job.Args.Slot, 0)) > 2*rallyLate {
		return err
	}
	_, err = w.d.Arenas.Rally(ctx, job.Args.GuildID)
	return err
}

func (w *rewardWorker) Work(ctx context.Context, job *river.Job[RewardArgs]) error {
	return w.d.reward(ctx, job.Args)
}

// reward gives each fighter one box of the released team and tells them. A run that stops
// halfway is retried and goes on with who still misses it.
func (s WorkerDeps) reward(ctx context.Context, a RewardArgs) error {
	h, err := s.DB.Hunts.Find(ctx, a.HuntID)
	if err != nil {
		return err
	}
	if a.Goal >= h.Reached {
		return fmt.Errorf("hunt: goal %d is not reached", a.Goal)
	}
	if err := releases.Load(ctx, s.DB); err != nil {
		return err
	}
	ids, err := fighters(ctx, s.DB, h)
	if err != nil {
		return err
	}

	failed := 0
	for _, id := range ids {
		if err := s.rewardOne(ctx, h, a.Goal, id); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Error("hunt: a fighter did not get their box", "err", err, "hunt", h.ID, "goal", a.Goal, "player_id", id)
			failed++
		}
	}
	slog.Info("hunt boxes given", "hunt", h.ID, "goal", a.Goal, "fighters", len(ids), "failed", failed)
	if failed > 0 {
		return fmt.Errorf("hunt: %d fighters did not get their box", failed)
	}
	return nil
}

// rewardOne gives one fighter their box, and queues the DM once it is theirs.
func (s WorkerDeps) rewardOne(ctx context.Context, h *models.Hunt, goal int, playerID string) error {
	ref := fmt.Sprintf("%s:%d", h.ID, goal)
	var given *models.Player
	err := s.DB.Tx(ctx, func(tx *models.DB) error {
		given = nil
		player, err := tx.Players.Where(ant.Eq(&models.Players.ID, playerID)).ForUpdate().Single(ctx)
		if models.IsNotFound(err) {
			return nil // erased meanwhile
		}
		if err != nil {
			return err
		}
		had, err := tx.Events.Where(
			ant.Eq(&models.Events.RefID, &ref),
			ant.Eq(&models.Events.PlayerID, playerID),
		).Exists(ctx)
		if err != nil || had {
			return err
		}
		given = player
		return lootbox.GrantSpecial(ctx, tx, ledger.SourceHunt, playerID, "", h.Ranking.V[goal], cards.Cards, ledger.WithRef(ref))
	})
	if err != nil || given == nil {
		return err
	}
	notifications.DispatchDm(s.Jobs, given, notifications.DmCategoryHunts, boxNotice(h, goal, s.Color, s.Mention))
	return nil
}
