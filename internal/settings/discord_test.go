package settings

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/disgoorg/disgo/rest"
)

// The ids must parse as snowflakes: they go through the bot's REST client.
const (
	stubGuildID  = "111111111111111111"
	stubUserID   = "222222222222222222"
	stubAdminRol = "333333333333333333"
)

// discordStub serves the endpoints the bot lookups read; handle answers
// every request. The lookups talk to it through the bot's REST client, so
// the answers go through disgo's own decoding.
func discordStub(t *testing.T, handle func(rw http.ResponseWriter, r *http.Request)) Discord {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		handle(rw, r)
	}))
	t.Cleanup(srv.Close)

	client := rest.NewClient("test-token", rest.WithURL(srv.URL))
	return NewBotDiscord(rest.New(client))
}

// guildBody is a guild with the given owner and roles; a permission value
// is the string bitfield Discord sends.
func guildBody(ownerID string, roles ...map[string]any) map[string]any {
	return map[string]any{
		"id":       stubGuildID,
		"name":     "Test Guild",
		"owner_id": ownerID,
		"roles":    roles,
	}
}

// roleBody is one role with its permission bitfield.
func roleBody(id, permissions string) map[string]any {
	return map[string]any{"id": id, "permissions": permissions}
}

// memberBody is one member wearing the given roles.
func memberBody(roleIDs ...string) map[string]any {
	return map[string]any{
		"user":  map[string]any{"id": stubUserID, "username": "member"},
		"roles": roleIDs,
	}
}

// serveMember routes the guild and member endpoints the tests configure.
func serveMember(guild map[string]any, member map[string]any) func(rw http.ResponseWriter, r *http.Request) {
	return func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/guilds/" + stubGuildID:
			_ = json.NewEncoder(rw).Encode(guild)
		case "/guilds/" + stubGuildID + "/members/" + stubUserID:
			if member == nil {
				// The member lookup 404s for a user who is not in the
				// server.
				http.Error(rw, `{"message": "Unknown Member", "code": 10007}`, http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(rw).Encode(member)
		default:
			http.Error(rw, `{"message": "404"}`, http.StatusNotFound)
		}
	}
}

// TestBotCanManageOwner: the owner manages the server without wearing any
// role at all.
func TestBotCanManageOwner(t *testing.T) {
	d := discordStub(t, serveMember(
		guildBody(stubUserID, roleBody(stubGuildID, "0")),
		memberBody(),
	))

	ok, err := d.CanManage(t.Context(), stubGuildID, stubUserID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("the owner should manage without any role")
	}
}

// TestBotCanManageRoleWithAdministrator: a worn role granting Administrator
// makes the member a manager.
func TestBotCanManageRoleWithAdministrator(t *testing.T) {
	d := discordStub(t, serveMember(
		guildBody("999999999999999999", roleBody(stubGuildID, "0"), roleBody(stubAdminRol, "8")),
		memberBody(stubAdminRol),
	))

	ok, err := d.CanManage(t.Context(), stubGuildID, stubUserID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("a member with an Administrator role should manage")
	}
}

// TestBotCanManageEveryoneRole: @everyone — the role wearing the guild's
// own id, never in a member's role list — granting Manage Server makes
// every member a manager.
func TestBotCanManageEveryoneRole(t *testing.T) {
	d := discordStub(t, serveMember(
		guildBody("999999999999999999", roleBody(stubGuildID, "32")),
		memberBody(),
	))

	ok, err := d.CanManage(t.Context(), stubGuildID, stubUserID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("@everyone with Manage Server should manage")
	}
}

// TestBotCanManagePlainMember: a member whose roles grant neither
// permission is not a manager.
func TestBotCanManagePlainMember(t *testing.T) {
	d := discordStub(t, serveMember(
		guildBody("999999999999999999", roleBody(stubGuildID, "0"), roleBody(stubAdminRol, "1024")),
		memberBody(stubAdminRol),
	))

	ok, err := d.CanManage(t.Context(), stubGuildID, stubUserID)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("a member without the permissions should not manage")
	}
}

// TestBotCanManageUnknownMember: a user who is not in the server manages
// nothing, without an error.
func TestBotCanManageUnknownMember(t *testing.T) {
	d := discordStub(t, serveMember(guildBody("999999999999999999", roleBody(stubGuildID, "32")), nil))

	ok, err := d.CanManage(t.Context(), stubGuildID, stubUserID)
	if err != nil {
		t.Fatalf("a missing member should answer false, not %v", err)
	}
	if ok {
		t.Fatal("a missing member should not manage")
	}
}

// TestBotTextChannels: the text and announcement channels come back by position, the voice
// and category ones dropped.
func TestBotTextChannels(t *testing.T) {
	d := discordStub(t, func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/guilds/"+stubGuildID+"/channels" {
			http.Error(rw, `{"message": "404"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(rw).Encode([]map[string]any{
			{"id": "444444444444444444", "type": 0, "name": "general", "position": 2},
			{"id": "555555555555555555", "type": 2, "name": "voice", "position": 0},
			{"id": "666666666666666666", "type": 0, "name": "lobby", "position": 1},
			{"id": "777777777777777777", "type": 4, "name": "text category", "position": 3},
			{"id": "888888888888888888", "type": 5, "name": "news", "position": 4},
		})
	})

	channels, err := d.TextChannels(t.Context(), stubGuildID)
	if err != nil {
		t.Fatal(err)
	}
	want := []Channel{
		{ID: "666666666666666666", Name: "lobby"},
		{ID: "444444444444444444", Name: "general"},
		{ID: "888888888888888888", Name: "news"},
	}
	if len(channels) != len(want) {
		t.Fatalf("channels = %+v, want %+v", channels, want)
	}
	for i := range want {
		if channels[i] != want[i] {
			t.Fatalf("channel %d = %+v, want %+v", i, channels[i], want[i])
		}
	}
}

// TestBotTextChannelsBadGuild: a guild id that is not a snowflake fails
// before any request is made.
func TestBotTextChannelsBadGuild(t *testing.T) {
	d := discordStub(t, func(rw http.ResponseWriter, _ *http.Request) {
		t.Error("the lookup should not have asked Discord")
		http.Error(rw, `{}`, http.StatusNotFound)
	})

	if _, err := d.TextChannels(t.Context(), "not-a-snowflake"); err == nil {
		t.Fatal("a bad guild id should fail")
	}
}

// The lookups satisfy the interface the service depends on.
var _ Discord = botDiscord{}
