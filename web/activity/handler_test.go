package activity

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/values"
	"github.com/yyewolf/rwbyadv3/web/auth"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// fakeOAuth answers with a fixed user id, or with the configured error.
type fakeOAuth struct {
	userID      string
	exchangeErr error
}

func (f fakeOAuth) Exchange(ctx context.Context, code string) (string, error) {
	if f.exchangeErr != nil {
		return "", f.exchangeErr
	}
	return "access-" + code, nil
}

func (f fakeOAuth) UserID(ctx context.Context, accessToken string) (string, error) {
	return f.userID, nil
}

// newActivityServer builds the Activity handler on its own mux, over a
// disposable Postgres given by TEST_DATABASE_URL (the tests skip without
// it), with a fake OAuth. It returns the server and the database.
func newActivityServer(t *testing.T, mode values.Mode, oauth OAuth, opts ...Option) (*httptest.Server, *models.DB) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if err := models.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	// The upgrade endpoints' engine schedules auto-bank jobs: the queue
	// client exists but never runs, so its rows pile up harmlessly.
	if err := jobs.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	jc, workers, err := jobs.New(pool)
	if err != nil {
		t.Fatal(err)
	}

	config := &env.Config{Mode: mode}
	config.Discord.App.ClientID = "app123"
	d := &deps.Deps{Config: config, DB: db, Jobs: jc, Workers: workers}

	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("activity test", "1.0.0"))

	// The session middleware comes from the shared Discord auth handler.
	auth.NewAuthHandler(d, mux)

	NewHandler(d, api, mux, oauth, opts...)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, db
}

// makePlayer inserts a player row, keeping reruns idempotent.
func makePlayer(t *testing.T, db *models.DB, id, username string) {
	t.Helper()
	if _, err := db.Players.Upsert(t.Context(), models.NewPlayer(id, username), ant.OnConflict(&models.Players.ID)); err != nil {
		t.Fatal(err)
	}
	// The shared test database keeps rows between runs, and a settings or
	// session test of a later run must not see this run's leftovers: take
	// the player and everything the endpoints wrote for them back out.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerSettings.Where(ant.Eq(&models.PlayerSettings.PlayerID, id)).Delete(ctx)
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(ctx)
		_, _ = db.Cookies.Where(ant.Eq(&models.Cookies.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})
}

// giveSelectedCard gives a player a selected Ruby card, like /select does.
func giveSelectedCard(t *testing.T, db *models.DB, playerID string) {
	t.Helper()
	ctx := t.Context()

	if _, err := db.CardTypes.Upsert(ctx, &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	card := &models.Card{
		PlayerID:        playerID,
		CardType:        "ruby",
		Available:       true,
		Level:           10,
		IndividualValue: 50,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdatePlayer(ctx, playerID, ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}
}

func doJSON(t *testing.T, srv *httptest.Server, method, path, body string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, b
}

func TestTokenCreatesSession(t *testing.T) {
	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: "42"})
	makePlayer(t, db, "42", "tokentest")

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/token", `{"code":"the-code"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}

	var out struct {
		AccessToken string `json:"accessToken"`
		Session     string `json:"session"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a token response: %s", body)
	}
	if out.AccessToken != "access-the-code" {
		t.Errorf("accessToken %q, want access-the-code", out.AccessToken)
	}
	if out.Session == "" {
		t.Fatal("no session in the response")
	}

	row, err := db.Cookies.Find(t.Context(), out.Session)
	if err != nil {
		t.Fatal(err)
	}
	if row.PlayerID != "42" {
		t.Errorf("session player %q, want 42", row.PlayerID)
	}
	now := time.Now()
	if exp := row.ExpiresAt; exp.Before(now.Add(6*24*time.Hour)) || exp.After(now.Add(8*24*time.Hour)) {
		t.Errorf("session expires %v, want about 7 days from %v", exp, now)
	}
}

func TestTokenUnknownPlayer(t *testing.T) {
	srv, _ := newActivityServer(t, values.Dev, fakeOAuth{userID: "43"})

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/token", `{"code":"c"}`)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("not an error body: %s", body)
	}
	if e.Error != "no_player" {
		t.Errorf("error %q, want no_player", e.Error)
	}
}

func TestBearerSessionAuthorizesAPI(t *testing.T) {
	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: "42"})
	makePlayer(t, db, "42", "bearerfan")
	giveSelectedCard(t, db, "42")

	session, err := websession.CreateSession(t.Context(), db, "42")
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/apis/activity/me", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+session)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		SelectedCard *struct {
			ID       string `json:"id"`
			CardType string `json:"cardType"`
			Name     string `json:"name"`
			Level    int64  `json:"level"`
		} `json:"selectedCard"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a me response: %s", body)
	}
	if out.ID != "42" {
		t.Errorf("id %q, want 42", out.ID)
	}
	if out.Name != "bearerfan" {
		t.Errorf("name %q, want bearerfan", out.Name)
	}
	if out.SelectedCard == nil {
		t.Fatal("no selected card")
	}
	if out.SelectedCard.CardType != "ruby" || out.SelectedCard.Name != "Ruby Rose" || out.SelectedCard.Level != 10 {
		t.Errorf("selected card %+v", out.SelectedCard)
	}

	// Without auth the request is refused, as the other authed routes do.
	resp2, body2 := doJSON(t, srv, http.MethodGet, "/apis/activity/me", "")
	if resp2.StatusCode != http.StatusUnauthorized && resp2.StatusCode != http.StatusFound {
		t.Fatalf("got %d %s", resp2.StatusCode, body2)
	}
}

func TestDevLoginOnlyInDev(t *testing.T) {
	srv, _ := newActivityServer(t, values.Preprod, fakeOAuth{userID: "42"})

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-login", `{"playerId":"42"}`)
	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
}

func TestDevLoginWorksInDev(t *testing.T) {
	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: "42"})
	makePlayer(t, db, "42", "devtester")

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-login", `{"playerId":"42"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Session == "" {
		t.Fatalf("not a dev-login response: %s", body)
	}
	row, err := db.Cookies.Find(t.Context(), out.Session)
	if err != nil {
		t.Fatal(err)
	}
	if row.PlayerID != "42" {
		t.Errorf("session player %q, want 42", row.PlayerID)
	}

	// A player the bot never saw has no session to mint.
	resp2, body2 := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-login", `{"playerId":"44"}`)
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown player: got %d %s", resp2.StatusCode, body2)
	}
}

func TestActivityConfig(t *testing.T) {
	srv, _ := newActivityServer(t, values.Dev, fakeOAuth{userID: "42"})

	resp, body := doJSON(t, srv, http.MethodGet, "/apis/activity/config", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out struct {
		ClientID string `json:"clientId"`
		Dev      bool   `json:"dev"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a config response: %s", body)
	}
	if out.ClientID != "app123" {
		t.Errorf("clientId %q, want app123", out.ClientID)
	}
	if !out.Dev {
		t.Error("dev is false in dev mode")
	}
}

// TestLaunchOpensTheGameOnce: a game launch of the instance names its game
// once; another instance, a trade launch, or a second read name none.
func TestLaunchOpensTheGameOnce(t *testing.T) {
	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: "43"})
	makePlayer(t, db, "43", "launchfan")
	t.Cleanup(func() {
		_, _ = db.ActivityLaunches.Where(ant.Eq(&models.ActivityLaunches.PlayerID, "43")).Delete(context.Background())
	})
	session, err := websession.CreateSession(t.Context(), db, "43")
	if err != nil {
		t.Fatal(err)
	}

	duel := uuid.New()
	for _, l := range []*models.ActivityLaunch{
		{InstanceID: "i-duel", PlayerID: "43", Kind: models.LaunchDuel, GameID: &duel, CreatedAt: time.Now()},
		{InstanceID: "i-trade", PlayerID: "43", Kind: models.LaunchTrade, CreatedAt: time.Now()},
	} {
		if err := db.RecordLaunch(t.Context(), l); err != nil {
			t.Fatal(err)
		}
	}

	read := func(instance string) *struct{ Kind, ID string } {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/apis/activity/launch?instance="+instance, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+session)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("launch in %q: %d %s", instance, resp.StatusCode, body)
		}
		var out struct {
			Launch *struct{ Kind, ID string } `json:"launch"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("not a launch response: %s", body)
		}
		return out.Launch
	}

	if got := read("i-other"); got != nil {
		t.Fatalf("launch in an instance nothing launched = %+v", got)
	}
	if got := read("i-trade"); got != nil {
		t.Fatalf("a trade launch read as a game = %+v", got)
	}
	if got := read("i-duel"); got == nil || got.Kind != models.LaunchDuel || got.ID != duel.String() {
		t.Fatalf("duel launch = %+v", got)
	}
	if got := read("i-duel"); got != nil {
		t.Fatalf("second read = %+v", got)
	}
	// The trade launch was not spent by the game reads.
	if l, err := db.TakeLaunch(t.Context(), "i-trade", "43", models.LaunchTrade); err != nil || l == nil {
		t.Fatalf("trade launch after game reads = %+v, %v", l, err)
	}
}

// TestLaunchGrimmIsAGameLaunch: a grimm launch of the instance reads back
// through /launch like the other game launches do.
func TestLaunchGrimmIsAGameLaunch(t *testing.T) {
	id := snowflake.New(time.Now()).String()
	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: id})
	makePlayer(t, db, id, "grimmlauncher")
	t.Cleanup(func() {
		_, _ = db.ActivityLaunches.Where(ant.Eq(&models.ActivityLaunches.PlayerID, id)).Delete(context.Background())
	})
	session, err := websession.CreateSession(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}

	fight := uuid.New()
	if err := db.RecordLaunch(t.Context(), &models.ActivityLaunch{
		InstanceID: "i-grimm",
		PlayerID:   id,
		Kind:       models.LaunchGrimm,
		GameID:     &fight,
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/apis/activity/launch?instance=i-grimm", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+session)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out struct {
		Launch *struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		} `json:"launch"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a launch response: %s", body)
	}
	if out.Launch == nil || out.Launch.Kind != models.LaunchGrimm || out.Launch.ID != fight.String() {
		t.Fatalf("grimm launch = %+v, want kind %q id %s", out.Launch, models.LaunchGrimm, fight)
	}
}
