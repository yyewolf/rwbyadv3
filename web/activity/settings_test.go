package activity

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/settings"
	"github.com/yyewolf/rwbyadv3/internal/values"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// fakeDiscord answers the settings service's Discord questions, recording
// what it was asked.
type fakeDiscord struct {
	canManage bool
	channels  []settings.Channel

	gotGuild, gotUser string
}

func (f *fakeDiscord) CanManage(_ context.Context, guildID, userID string) (bool, error) {
	f.gotGuild, f.gotUser = guildID, userID
	return f.canManage, nil
}

func (f *fakeDiscord) TextChannels(_ context.Context, _ string) ([]settings.Channel, error) {
	return f.channels, nil
}

// callAs sends a request carrying the player's bearer session and returns
// the response with its body.
func callAs(t *testing.T, srv *httptest.Server, method, path, session, body string) (*http.Response, []byte) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+session)
	resp, err := http.DefaultClient.Do(req)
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

// errorCode decodes the API error envelope's code, "" when there is none.
func errorCode(t *testing.T, body []byte) string {
	t.Helper()

	var e struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("not an error body: %s", body)
	}
	if e.Error == nil {
		return ""
	}
	return e.Error.Code
}

// devSession is a dev-mode server with a player logged in. It returns the
// server, the database and the player's bearer session.
func devSession(t *testing.T, opts ...Option) (*httptest.Server, *models.DB, string) {
	t.Helper()

	srv, db := newActivityServer(t, values.Dev, fakeOAuth{userID: "42"}, opts...)
	makePlayer(t, db, "42", "settingsfan")

	session, err := websession.CreateSession(t.Context(), db, "42")
	if err != nil {
		t.Fatal(err)
	}
	return srv, db, session
}

// TestSettingsDMInstance: a dev instance without a guild answers a null
// server part and the player's DM toggles with their defaults.
func TestSettingsDMInstance(t *testing.T) {
	srv, _, session := devSession(t, WithDiscord(&fakeDiscord{}))

	resp, body := callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance=dev", session, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}

	var out activitySettings
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a settings response: %s", body)
	}
	if out.Guild != nil {
		t.Fatalf("guild = %+v, want null in a DM", out.Guild)
	}
	if len(out.Player.Toggles) != len(settings.PlayerToggles) {
		t.Fatalf("%d player toggles, want %d", len(out.Player.Toggles), len(settings.PlayerToggles))
	}
	for i, toggle := range out.Player.Toggles {
		want := settings.PlayerToggles[i]
		if toggle.Key != want.Key || toggle.Label != want.Label || !toggle.Enabled {
			t.Fatalf("player toggle %d = %+v, want %s/%s on", i, toggle, want.Key, want.Label)
		}
	}
}

// TestSettingsNonManager: a member without Manage Server sees the server's
// channel only, and every change is refused.
func TestSettingsNonManager(t *testing.T) {
	guild := snowflake.New(time.Now()).String()
	discord := &fakeDiscord{}
	srv, _, session := devSession(t, WithDiscord(discord))
	instance := "dev-" + guild

	resp, body := callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance="+instance, session, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out activitySettings
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a settings response: %s", body)
	}
	if out.Guild == nil {
		t.Fatal("guild is null, want the server block")
	}
	if out.Guild.CanManage {
		t.Error("canManage = true, want false")
	}
	if len(out.Guild.Channels) != 0 || len(out.Guild.Toggles) != 0 {
		t.Errorf("channels/toggles = %+v/%+v, want empty", out.Guild.Channels, out.Guild.Toggles)
	}
	if discord.gotGuild != guild || discord.gotUser != "42" {
		t.Errorf("asked about guild %q user %q, want %q/42", discord.gotGuild, discord.gotUser, guild)
	}

	// A toggle change is refused with the not_manager code.
	resp, body = callAs(t, srv, http.MethodPut, "/apis/activity/settings/guild?instance="+instance, session,
		`{"key":"duels","enabled":false}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if code := errorCode(t, body); code != "not_manager" {
		t.Errorf("error code %q, want not_manager", code)
	}

	// So is a channel change.
	resp, body = callAs(t, srv, http.MethodPut, "/apis/activity/settings/guild?instance="+instance, session,
		`{"channelId":"c-1"}`)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if code := errorCode(t, body); code != "not_manager" {
		t.Errorf("error code %q, want not_manager", code)
	}
}

// TestSettingsManager: a manager reads the server block, flips a toggle and
// points the announcement channel at one of the server's channels, and the
// changes are still there on the next read.
func TestSettingsManager(t *testing.T) {
	guild := snowflake.New(time.Now()).String()
	discord := &fakeDiscord{
		canManage: true,
		channels: []settings.Channel{
			{ID: "c-general", Name: "general"},
			{ID: "c-lobby", Name: "lobby"},
		},
	}
	srv, _, session := devSession(t, WithDiscord(discord))
	instance := "dev-" + guild

	resp, body := callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance="+instance, session, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var out activitySettings
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a settings response: %s", body)
	}
	if out.Guild == nil || !out.Guild.CanManage {
		t.Fatalf("guild = %+v, want a manager's block", out.Guild)
	}
	if len(out.Guild.Channels) != 2 || out.Guild.Channels[0].Name != "general" {
		t.Fatalf("channels = %+v, want the fake's two in order", out.Guild.Channels)
	}
	if len(out.Guild.Toggles) != len(settings.GuildToggles) {
		t.Fatalf("%d guild toggles, want %d", len(out.Guild.Toggles), len(settings.GuildToggles))
	}

	// Flip the market announcements toggle on.
	resp, body = callAs(t, srv, http.MethodPut, "/apis/activity/settings/guild?instance="+instance, session,
		`{"key":"market_announcements","enabled":true}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	var block activityGuildSettings
	if err := json.Unmarshal(body, &block); err != nil {
		t.Fatalf("not a guild block: %s", body)
	}
	marketOn := false
	for _, toggle := range block.Toggles {
		if toggle.Key == "market_announcements" {
			marketOn = toggle.Enabled
		}
	}
	if !marketOn {
		t.Fatalf("market_announcements stayed off: %s", body)
	}

	// The channel goes to one of the server's channels and stays set.
	resp, body = callAs(t, srv, http.MethodPut, "/apis/activity/settings/guild?instance="+instance, session,
		`{"channelId":"c-lobby"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &block); err != nil {
		t.Fatalf("not a guild block: %s", body)
	}
	if block.ChannelID != "c-lobby" {
		t.Fatalf("channelId = %q, want c-lobby", block.ChannelID)
	}

	// A fresh read sees both changes.
	resp, body = callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance="+instance, session, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a settings response: %s", body)
	}
	if out.Guild.ChannelID != "c-lobby" {
		t.Errorf("channelId = %q, want c-lobby", out.Guild.ChannelID)
	}
	for _, toggle := range out.Guild.Toggles {
		if toggle.Key == "market_announcements" && !toggle.Enabled {
			t.Error("market_announcements did not stick")
		}
	}

	// The player's own DM toggle flips too, and persists.
	resp, body = callAs(t, srv, http.MethodPut, "/apis/activity/settings/player", session,
		`{"key":"market","enabled":false}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	resp, body = callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance=dev", session, "")
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a settings response: %s", body)
	}
	for _, toggle := range out.Player.Toggles {
		if toggle.Key == "market" && toggle.Enabled {
			t.Error("the market DM toggle did not stick")
		}
	}
}

// TestSettingsForeignChannel: a channel that is not one of the server's
// text channels is refused and nothing is saved.
func TestSettingsForeignChannel(t *testing.T) {
	guild := snowflake.New(time.Now()).String()
	discord := &fakeDiscord{
		canManage: true,
		channels:  []settings.Channel{{ID: "c-general", Name: "general"}},
	}
	srv, _, session := devSession(t, WithDiscord(discord))
	instance := "dev-" + guild

	resp, body := callAs(t, srv, http.MethodPut, "/apis/activity/settings/guild?instance="+instance, session,
		`{"channelId":"c-nope"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if code := errorCode(t, body); code != "unknown_channel" {
		t.Errorf("error code %q, want unknown_channel", code)
	}

	// The refusal left the channel unset: a plain read shows no channel.
	discord.canManage = false
	resp, body = callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance="+instance, session, "")
	var out activitySettings
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("not a settings response: %s", body)
	}
	if out.Guild == nil || out.Guild.ChannelID != "" {
		t.Fatalf("guild = %+v, want an unset channel", out.Guild)
	}
}

// TestSettingsUnknownKey: a key that is no toggle is refused, for the
// player's own toggles as well as the server's.
func TestSettingsUnknownKey(t *testing.T) {
	guild := snowflake.New(time.Now()).String()
	discord := &fakeDiscord{canManage: true}
	srv, _, session := devSession(t, WithDiscord(discord))
	instance := "dev-" + guild

	resp, body := callAs(t, srv, http.MethodPut, "/apis/activity/settings/player", session,
		`{"key":"nope","enabled":true}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if code := errorCode(t, body); code != "unknown_setting" {
		t.Errorf("error code %q, want unknown_setting", code)
	}

	resp, body = callAs(t, srv, http.MethodPut, "/apis/activity/settings/guild?instance="+instance, session,
		`{"key":"nope","enabled":true}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if code := errorCode(t, body); code != "unknown_setting" {
		t.Errorf("error code %q, want unknown_setting", code)
	}
}

// TestSettingsForeignInstance: an instance whose users do not carry the
// player is refused, the same foreign_instance refusal the hub closes
// sockets with.
func TestSettingsForeignInstance(t *testing.T) {
	// A Discord API stand-in whose one instance does not carry the player.
	users := []string{"someone-else"}
	instanceAPI := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"instance_id": "i-real",
			"location":    map[string]any{"guild_id": "g-real", "channel_id": "c-real"},
			"users":       users,
		})
	}))
	defer instanceAPI.Close()

	srv, _, session := devSession(t,
		WithDiscord(&fakeDiscord{}),
		WithInstances(&activities.Client{BaseURL: instanceAPI.URL, AppID: "42", Token: "tok"}))

	resp, body := callAs(t, srv, http.MethodGet, "/apis/activity/settings?instance=i-real", session, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if code := errorCode(t, body); code != "foreign_instance" {
		t.Errorf("error code %q, want foreign_instance", code)
	}
}
