package comeback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/disgoorg/disgo/cache"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// testDB is a scratch database: the job counts every row of its table, which
// other runs would leave behind in the shared one.
func testDB(t *testing.T) *models.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	scratch := fmt.Sprintf("comeback_test_%d", rand.Int64())
	admin := func(sql string) {
		conn, err := pgx.Connect(context.Background(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	admin("CREATE DATABASE " + scratch)
	t.Cleanup(func() { admin("DROP DATABASE " + scratch + " WITH (FORCE)") })

	u.Path = "/" + scratch
	pool, err := pgxpool.New(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// fakeDiscord records the channels posted to and fails those in errs.
type fakeDiscord struct {
	tried []snowflake.ID
	errs  map[snowflake.ID]error
}

func (f *fakeDiscord) CreateMessage(channel snowflake.ID, _ discord.MessageCreate, _ ...rest.RequestOpt) (*discord.Message, error) {
	f.tried = append(f.tried, channel)
	if err := f.errs[channel]; err != nil {
		return nil, err
	}
	return &discord.Message{ID: channel + 1000}, nil
}

// old is a server from before v3 whose system channel is its id plus 100.
func old(id snowflake.ID) discord.CacheGuild {
	channel := id + 100
	return discord.CacheGuild{
		Guild:    discord.Guild{ID: id, SystemChannelID: &channel},
		JoinedAt: launch.Add(-time.Hour),
	}
}

func worker(db *models.DB, total int, guilds ...discord.CacheGuild) (*JobWorker, *fakeDiscord) {
	c := cache.New(cache.WithCaches(cache.FlagGuilds))
	for _, g := range guilds {
		c.AddGuild(g)
	}
	f := &fakeDiscord{errs: map[snowflake.ID]error{}}
	return &JobWorker{DB: db, Discord: f, Guilds: c, Sightings: NewSightings(db), Total: total}, f
}

func run(t *testing.T, w *JobWorker, times int) {
	t.Helper()
	for range times {
		if err := w.Work(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	}
}

func wantTried(t *testing.T, f *fakeDiscord, want ...snowflake.ID) {
	t.Helper()
	if !slices.Equal(f.tried, want) {
		t.Errorf("posted to %v, want %v", f.tried, want)
	}
}

func row(t *testing.T, db *models.DB, id string) *models.ComebackGuild {
	t.Helper()
	r, err := db.ComebackGuilds.Where(ant.Eq(&models.ComebackGuilds.GuildID, id)).Single(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPostsOnceAServerUpToTheTotal(t *testing.T) {
	db := testDB(t)
	w, f := worker(db, 2, old(1), old(2), old(3))
	w.Sightings.Chatting("3")

	run(t, w, 1)
	wantTried(t, f, 103) // one server a run, the one people talk in first
	run(t, w, 4)
	wantTried(t, f, 103, 101)

	r := row(t, db, "3")
	if r.ChannelID == nil || *r.ChannelID != "103" || r.MessageID == nil || *r.MessageID != "1103" {
		t.Errorf("the post is not recorded: %+v", r)
	}

	// A higher total goes on with the rest and repeats nobody.
	w.Total = 10
	run(t, w, 4)
	wantTried(t, f, 103, 101, 102)
}

func TestZeroTotalPostsNothing(t *testing.T) {
	w, f := worker(testDB(t), 0, old(1))
	run(t, w, 2)
	wantTried(t, f)
}

func TestSkipsServersThatShouldNotGetIt(t *testing.T) {
	db := testDB(t)
	recent, silent := old(1), old(2)
	recent.JoinedAt = launch
	silent.SystemChannelID = nil
	w, f := worker(db, 10, recent, silent, old(3), old(4), old(5))
	w.Sightings.Playing(t.Context(), "3")
	if err := db.SaveGuildSetting(t.Context(), models.DefaultGuildSetting("4")); err != nil {
		t.Fatal(err)
	}
	w.Guilds.SetGuildUnavailable(5, true)

	run(t, w, 3)
	wantTried(t, f)
}

func TestWaitsForEveryServerToLoad(t *testing.T) {
	w, f := worker(testDB(t), 10, old(1))
	w.Guilds.SetGuildUnready(2, true)
	run(t, w, 1)
	wantTried(t, f)
}

func TestARefusalMovesOnAndDoesNotCount(t *testing.T) {
	db := testDB(t)
	w, f := worker(db, 1, old(1), old(2), old(3))
	f.errs[101] = &rest.Error{Code: rest.JSONErrorCodeMissingAccess}

	run(t, w, 3)
	wantTried(t, f, 101, 102)
	if !row(t, db, "1").Refused {
		t.Error("the refusal is not recorded")
	}
}

func TestRefusalsPerRunAreBounded(t *testing.T) {
	var guilds []discord.CacheGuild
	for id := range snowflake.ID(refusalsPerRun + 3) {
		guilds = append(guilds, old(id+1))
	}
	w, f := worker(testDB(t), 10, guilds...)
	for _, g := range guilds {
		f.errs[*g.SystemChannelID] = &rest.Error{Code: rest.JSONErrorCodeMissingAccess}
	}
	run(t, w, 1)
	if len(f.tried) != refusalsPerRun {
		t.Errorf("tried %d servers, want %d", len(f.tried), refusalsPerRun)
	}
}

// A timeout may come after Discord took the message: the server is not
// tried again, and it counts.
func TestAnUnknownOutcomeIsNeverRetried(t *testing.T) {
	w, f := worker(testDB(t), 1, old(1), old(2))
	f.errs[101] = errors.New("timeout")
	if err := w.Work(t.Context(), nil); err == nil {
		t.Error("the error is lost")
	}
	run(t, w, 2)
	wantTried(t, f, 101)
}

func TestRecordsWhoLeftAndWhoCameBack(t *testing.T) {
	db := testDB(t)
	w, _ := worker(db, 3, old(1), old(2), old(3))
	run(t, w, 3)

	w.Guilds.RemoveGuild(1)
	w.Guilds.RemoveGuild(2)
	w.Guilds.SetGuildUnavailable(2, true)
	w.Sightings.Playing(t.Context(), "3")
	run(t, w, 1)

	if row(t, db, "1").LeftAt == nil {
		t.Error("the server that removed the bot is not recorded")
	}
	if row(t, db, "2").LeftAt != nil {
		t.Error("a server that is down counts as gone")
	}
	if row(t, db, "3").PlayingSince == nil {
		t.Error("the server that came back is not recorded")
	}
}
