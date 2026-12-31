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
	"github.com/yyewolf/rwbyadv3/web/auth"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// fakeOAuth answers with a fixed user, or with the configured error.
type fakeOAuth struct {
	userID      string
	username    string
	exchangeErr error
	userErr     error
}

func (f fakeOAuth) Exchange(ctx context.Context, code string) (string, error) {
	if f.exchangeErr != nil {
		return "", f.exchangeErr
	}
	return "access-" + code, nil
}

func (f fakeOAuth) User(ctx context.Context, accessToken string) (OAuthUser, error) {
	if f.userErr != nil {
		return OAuthUser{}, f.userErr
	}
	return OAuthUser{ID: f.userID, Username: f.username}, nil
}

// newActivityServer builds the Activity handler on its own mux, over a
// disposable Postgres given by TEST_DATABASE_URL (the tests skip without
// it), with a fake OAuth. It returns the server and the database.
func newActivityServer(t *testing.T, mode env.Mode, oauth OAuth, opts ...Option) (*httptest.Server, *models.DB) {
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
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: "42"})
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
	srv, _ := newActivityServer(t, env.Dev, fakeOAuth{userID: "43"})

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
	// The access token comes back with the error: the welcome screen
	// finishes the SDK handshake and begins with it.
	var tok struct {
		AccessToken string `json:"accessToken"`
	}
	_ = json.Unmarshal(body, &tok)
	if tok.AccessToken != "access-c" {
		t.Errorf("accessToken %q, want access-c", tok.AccessToken)
	}
}

// cleanupStarted removes everything a start through the welcome screen
// leaves behind when the test ends, children before the player row.
func cleanupStarted(t *testing.T, db *models.DB, id string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Events.Where(ant.Eq(&models.Events.PlayerID, id)).Delete(ctx)
		_, _ = db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, id)).Delete(ctx)
		_, _ = db.Cookies.Where(ant.Eq(&models.Cookies.PlayerID, id)).Delete(ctx)
		_, _ = db.Dailies.Where(ant.Eq(&models.Dailies.PlayerID, id)).Delete(ctx)
		_, _ = db.GithubStars.Where(ant.Eq(&models.GithubStars.PlayerID, id)).Delete(ctx)
		_, _ = db.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, id)).Delete(ctx)
		_, _ = db.Players.Where(ant.Eq(&models.Players.ID, id)).Delete(ctx)
	})
}

// TestBeginCreatesPlayer: Begin on the welcome screen creates the player
// under their Discord name, with the starter box, and logs them in.
func TestBeginCreatesPlayer(t *testing.T) {
	srv, db := newActivityServer(t, env.Prod, fakeOAuth{userID: "4400000000000000044", username: "newcomer"})
	cleanupStarted(t, db, "4400000000000000044")

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/begin", `{"accessToken":"tok"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out struct {
		Session     string `json:"session"`
		WelcomeBack string `json:"welcomeBack"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a begin response: %s", body)
	}
	if out.Session == "" || out.WelcomeBack != "" {
		t.Fatalf("begin = %+v, want a session and no welcome back", out)
	}
	row, err := db.Cookies.Find(t.Context(), out.Session)
	if err != nil {
		t.Fatal(err)
	}
	if row.PlayerID != "4400000000000000044" {
		t.Errorf("session player %q", row.PlayerID)
	}
	player, err := db.Players.Find(t.Context(), "4400000000000000044")
	if err != nil {
		t.Fatal(err)
	}
	if player.Username != "newcomer" {
		t.Errorf("username %q, want newcomer", player.Username)
	}
	n, err := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, player.ID)).Count(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d boxes, want the starter box", n)
	}

	// A second Begin (two tabs, or /begin meanwhile) only logs in.
	resp, body = doJSON(t, srv, http.MethodPost, "/apis/activity/begin", `{"accessToken":"tok"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second begin got %d %s", resp.StatusCode, body)
	}
	if n, _ := db.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, player.ID)).Count(t.Context()); n != 1 {
		t.Errorf("%d boxes after a second begin, want 1", n)
	}
}

// TestBeginRefusesBadToken: a token Discord does not know creates nothing.
func TestBeginRefusesBadToken(t *testing.T) {
	srv, _ := newActivityServer(t, env.Prod, fakeOAuth{userErr: io.ErrUnexpectedEOF})
	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/begin", `{"accessToken":"forged"}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d %s, want 403", resp.StatusCode, body)
	}
	resp, body = doJSON(t, srv, http.MethodPost, "/apis/activity/begin", `{}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty body got %d %s, want 400", resp.StatusCode, body)
	}
}

// TestDevBeginOnlyInDev: the dev start exists in dev mode only.
func TestDevBeginOnlyInDev(t *testing.T) {
	srv, _ := newActivityServer(t, env.Prod, fakeOAuth{})
	resp, _ := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-begin", `{"playerId":"1"}`)
	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("prod dev-begin got %d, want no route", resp.StatusCode)
	}

	srv, db := newActivityServer(t, env.Dev, fakeOAuth{})
	cleanupStarted(t, db, "4500000000000000045")
	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-begin", `{"playerId":"4500000000000000045"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dev-begin got %d %s", resp.StatusCode, body)
	}
}

func TestBearerSessionAuthorizesAPI(t *testing.T) {
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: "42"})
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
	srv, _ := newActivityServer(t, env.Preprod, fakeOAuth{userID: "42"})

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-login", `{"playerId":"42"}`)
	if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
}

func TestDevLoginWorksInDev(t *testing.T) {
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: "42"})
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
	srv, _ := newActivityServer(t, env.Dev, fakeOAuth{userID: "42"})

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
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: "43"})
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
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: id})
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

// meFirstSteps reads /me's getting started list with a session.
func meFirstSteps(t *testing.T, srv *httptest.Server, session string) *firstSteps {
	t.Helper()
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
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me got %d %s", resp.StatusCode, body)
	}
	var out struct {
		FirstSteps *firstSteps `json:"firstSteps"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a me response: %s", body)
	}
	return out.FirstSteps
}

// TestMeFirstSteps: a new player's /me carries the getting started list,
// which ticks off from what they own; a player past the window gets none.
func TestMeFirstSteps(t *testing.T) {
	const id = "4600000000000000046"
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{userID: id, username: "stepper"})
	cleanupStarted(t, db, id)
	t.Cleanup(func() {
		_, _ = db.Cards.Where(ant.Eq(&models.Cards.PlayerID, id)).Delete(context.Background())
	})

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/begin", `{"accessToken":"tok"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("begin got %d %s", resp.StatusCode, body)
	}
	var started struct {
		Session string `json:"session"`
	}
	_ = json.Unmarshal(body, &started)

	steps := meFirstSteps(t, srv, started.Session)
	if steps == nil || *steps != (firstSteps{}) {
		t.Fatalf("first steps = %+v, want all four to do", steps)
	}

	giveSelectedCard(t, db, id)
	steps = meFirstSteps(t, srv, started.Session)
	if steps == nil || !steps.Box || steps.Grimm || steps.Dungeon || steps.Mission {
		t.Fatalf("first steps = %+v, want only the box done", steps)
	}

	// Hide puts the list away for the player, whatever the device.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/apis/activity/first-steps/hide", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+started.Session)
	hideResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	hideResp.Body.Close()
	if hideResp.StatusCode != http.StatusOK {
		t.Fatalf("hide got %d", hideResp.StatusCode)
	}
	if steps := meFirstSteps(t, srv, started.Session); steps != nil {
		t.Fatalf("first steps = %+v after Hide, want none", steps)
	}
	if err := db.UpdatePlayer(t.Context(), id, ant.Set(&models.Players.FirstStepsHidden, false)); err != nil {
		t.Fatal(err)
	}

	// Past the window the list is gone, steps left or not.
	if err := db.UpdatePlayer(t.Context(), id, ant.Set(&models.Players.CreatedAt, time.Now().Add(-firstStepsWindow-time.Hour))); err != nil {
		t.Fatal(err)
	}
	if steps := meFirstSteps(t, srv, started.Session); steps != nil {
		t.Fatalf("first steps = %+v past the window, want none", steps)
	}
}

// TestSuspendedPlayerCannotLogIn: the page gets a code of its own, to say so.
func TestSuspendedPlayerCannotLogIn(t *testing.T) {
	srv, db := newActivityServer(t, env.Dev, fakeOAuth{})
	makePlayer(t, db, "45", "suspended")
	set := func(until *time.Time) {
		if err := db.UpdatePlayer(context.Background(), "45", ant.Set(&models.Players.SuspendedUntil, until)); err != nil {
			t.Fatal(err)
		}
	}
	set(&models.SuspendedForGood)
	t.Cleanup(func() { set(nil) })

	resp, body := doJSON(t, srv, http.MethodPost, "/apis/activity/dev-login", `{"playerId":"45"}`)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), `"suspended"`) {
		t.Errorf("login = %d %s, want 403 suspended", resp.StatusCode, body)
	}
}
