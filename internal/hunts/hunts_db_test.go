package hunts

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

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

type fakeDiscord struct{ sent []discord.MessageCreate }

func (f *fakeDiscord) CreateMessage(_ snowflake.ID, m discord.MessageCreate, _ ...rest.RequestOpt) (*discord.Message, error) {
	f.sent = append(f.sent, m)
	return &discord.Message{}, nil
}

// testService runs over a database of its own: a tick moves every open hunt.
func testService(t *testing.T) (*Service, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	name := fmt.Sprintf("hunts_test_%d", rand.Int64())
	admin := func(sql string) {
		conn, err := pgx.Connect(context.Background(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close(context.Background())
		if _, err := conn.Exec(context.Background(), sql); err != nil {
			t.Error(err)
		}
	}
	admin("CREATE DATABASE " + name)
	t.Cleanup(func() { admin("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)") })

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := errors.Join(models.Migrate(t.Context(), pool), jobs.Migrate(t.Context(), pool)); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	jc, _, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	// Three held back teams of two and one in the boxes.
	previous := cards.Cards
	held := false
	cards.Cards = map[string]*cards.Card{}
	for _, team := range []string{"A", "B", "C", "Out"} {
		for _, n := range []string{"1", "2"} {
			c := &cards.Card{ID: team + n, Name: team + n, Categories: []string{"Team " + team}}
			if team != "Out" {
				c.Lootable = &held
			}
			cards.Cards[c.ID] = c
		}
	}
	t.Cleanup(func() { cards.Cards = previous; cards.SetReleases(nil) })
	return &Service{DB: db, Jobs: jc}, pool
}

func queued(t *testing.T, pool *pgxpool.Pool, kind string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM river_job WHERE kind = $1", kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// winArena writes a won arena of the hunt, where each player dealt the damage.
func winArena(t *testing.T, s *Service, at time.Time, damage map[string]int) {
	t.Helper()
	a := &models.Arena{GuildID: "1", BossType: "beowolf", MaxHealth: 1000, DamageDealt: 1000, Status: models.ArenaWon, EndsAt: at}
	if err := s.DB.Arenas.Insert(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Arenas.Where(ant.Eq(&models.Arenas.ID, a.ID)).Update(t.Context(), ant.Set(&models.Arenas.CreatedAt, at)); err != nil {
		t.Fatal(err)
	}
	for id, dmg := range damage {
		if err := s.DB.PveFights.Insert(t.Context(), &models.PveFight{
			PlayerID: id, Kind: models.PveKindArena, ArenaID: &a.ID, Status: models.PveFinished, BossDamage: dmg,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHuntRunsByItself(t *testing.T) {
	s, pool := testService(t)
	ctx := t.Context()
	channel := "123456789012345678"
	for _, g := range []struct {
		id string
		on bool
	}{{"home", true}, {"other", true}, {"quiet", false}} {
		row := models.DefaultGuildSetting(g.id)
		row.NotificationChannelID, row.HuntAnnouncements = &channel, g.on
		if err := s.DB.SaveGuildSetting(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"p1", "p2", "idle"} {
		if err := s.DB.Players.Insert(ctx, models.NewPlayer(id, id)); err != nil {
			t.Fatal(err)
		}
	}

	plan := Plan{Name: "Test", HomeGuildID: "home", Teams: []string{"Team A", "Team B", "Team C"}, Goals: []int{1, 2}, Vote: time.Hour, Hunt: 48 * time.Hour}
	released := plan
	released.Teams = []string{"Team A", "Team B", "Team Out"}
	var refused Refused
	if _, err := s.Create(ctx, "admin", released); !errors.As(err, &refused) {
		t.Fatalf("a released team in the vote: %v", err)
	}
	h, err := s.Create(ctx, "admin", plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, "admin", plan); !errors.As(err, &refused) {
		t.Fatalf("a second open hunt: %v", err)
	}
	reload := func() *models.Hunt {
		t.Helper()
		row, err := s.DB.Hunts.Find(ctx, h.ID)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	tick := func(at time.Time) {
		t.Helper()
		// Twice: a tick with nothing new to do must change nothing.
		for range 2 {
			if err := s.Tick(ctx, at); err != nil {
				t.Fatal(err)
			}
		}
	}

	// The vote.
	tick(time.Now())
	if got := reload().Status; got != models.HuntVoting {
		t.Fatalf("status %s, want voting", got)
	}
	if n := queued(t, pool, "hunt_post"); n != 2 {
		t.Errorf("%d vote posts, want one in each of the 2 servers that want them", n)
	}
	for id, teams := range map[string][]string{"p1": {"Team C", "Team B"}, "p2": {"Team A"}} {
		if err := s.Vote(ctx, h.ID, id, teams); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Vote(ctx, h.ID, "p2", []string{"Team C"}); err != nil {
		t.Fatalf("changing a vote: %v", err)
	}
	for _, bad := range [][]string{{}, {"Team Out"}, {"Team A", "Team A"}, {"Team A", "Team B", "Team C"}} {
		if err := s.Vote(ctx, h.ID, "p1", bad); !errors.As(err, &refused) {
			t.Errorf("Vote(%v) = %v, want it refused", bad, err)
		}
	}

	// The vote closes on C then B, and the home server gets a boss.
	opened := reload().VoteEndsAt
	tick(opened.Add(time.Second))
	row := reload()
	if row.Status != models.HuntRunning || !slices.Equal(row.Ranking.V, []string{"Team C", "Team B"}) {
		t.Fatalf("status %s, ranking %v", row.Status, row.Ranking.V)
	}
	if n := queued(t, pool, "hunt_rally"); n != 1 {
		t.Errorf("%d rallies at the opening, want 1 at home", n)
	}
	if err := s.Vote(ctx, h.ID, "p1", []string{"Team A"}); !errors.As(err, &refused) {
		t.Errorf("a vote after the close: %v", err)
	}
	if cards.Cards["C1"].IsLootable() {
		t.Fatal("the team is out before its goal")
	}

	// An arena from before the hunt does not count; the next one does.
	winArena(t, s, opened.Add(-time.Minute), map[string]int{"idle": 1000})
	tick(opened.Add(time.Minute))
	if got := reload().Reached; got != 0 {
		t.Fatalf("reached %d with no win in the hunt", got)
	}
	winArena(t, s, opened.Add(time.Minute), map[string]int{"p1": 995, "idle": 5})
	tick(opened.Add(2 * time.Minute))
	if row = reload(); row.Reached != 1 || row.Status != models.HuntRunning {
		t.Fatalf("reached %d, status %s", row.Reached, row.Status)
	}
	if !cards.Cards["C1"].IsLootable() || !cards.Cards["C2"].IsLootable() || cards.Cards["B1"].IsLootable() {
		t.Error("the first goal must release Team C alone")
	}

	// Its boxes go to who earned a share, once.
	for range 2 {
		if err := (WorkerDeps{Service: s}).reward(ctx, RewardArgs{HuntID: h.ID, Goal: 0}); err != nil {
			t.Fatal(err)
		}
	}
	boxes, err := s.DB.LootBoxes.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 || boxes[0].PlayerID != "p1" || *boxes[0].SetID != "Team C" {
		t.Errorf("%d boxes, want one of Team C for p1", len(boxes))
	}
	if n := queued(t, pool, "send_dm"); n != 1 {
		t.Errorf("%d DMs, want one for the one box", n)
	}

	// The finale is for every server, and the end closes it.
	tick(row.EndsAt.Add(-59 * time.Minute))
	if n := queued(t, pool, "hunt_rally"); n != 3 {
		t.Errorf("%d rallies after the finale, want 1 + 2", n)
	}
	tick(row.EndsAt.Add(time.Minute))
	if got := reload().Status; got != models.HuntRunning {
		t.Errorf("status %s while the last arenas may still be won", got)
	}
	tick(row.EndsAt.Add(16 * time.Minute))
	if got := reload().Status; got != models.HuntFinished {
		t.Errorf("status %s, want finished", got)
	}
	if n := queued(t, pool, "hunt_post"); n != 8 {
		t.Errorf("%d posts, want vote, hunt, goal and end in 2 servers", n)
	}

	// The posts go out as Discord takes them.
	out := &fakeDiscord{}
	post := &postWorker{d: WorkerDeps{Service: s, Discord: out}}
	for _, n := range []string{noticeHunt, noticeGoal, noticeEnd} {
		if err := post.Work(ctx, &river.Job[PostArgs]{Args: PostArgs{HuntID: h.ID, GuildID: "home", Notice: n}}); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	if len(out.sent) != 3 {
		t.Errorf("sent %d posts, want 3", len(out.sent))
	}

	// The teams that lost stay held: the next hunt can take them.
	plan.Teams, plan.Goals = []string{"Team A", "Team B"}, []int{1}
	if _, err := s.Create(ctx, "admin", plan); err != nil {
		t.Errorf("a hunt after the first: %v", err)
	}
}
