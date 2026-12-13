package activities

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testClient(t *testing.T, h http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, AppID: "42", Token: "tok"}
}

const instanceJSON = `{"instance_id":"i-1","location":{"guild_id":"g1","channel_id":"c1"},"users":["u1","u2"]}`

func TestInstanceParses(t *testing.T) {
	var gotPath, gotAuth string
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(instanceJSON))
	}))

	inst, err := c.Instance(context.Background(), "i-1")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/applications/42/activity-instances/i-1" {
		t.Errorf("path: got %q, want /applications/42/activity-instances/i-1", gotPath)
	}
	if gotAuth != "Bot tok" {
		t.Errorf("authorization: got %q, want %q", gotAuth, "Bot tok")
	}
	if inst.ID != "i-1" {
		t.Errorf("ID: got %q, want %q", inst.ID, "i-1")
	}
	if inst.GuildID != "g1" {
		t.Errorf("GuildID: got %q, want %q", inst.GuildID, "g1")
	}
	if inst.ChannelID != "c1" {
		t.Errorf("ChannelID: got %q, want %q", inst.ChannelID, "c1")
	}
	if len(inst.Users) != 2 || inst.Users[0] != "u1" || inst.Users[1] != "u2" {
		t.Errorf("Users: got %v, want [u1 u2]", inst.Users)
	}
	if !inst.Has("u2") {
		t.Error("Has(u2) = false, want true")
	}
}

func TestInstanceNotFound(t *testing.T) {
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))

	_, err := c.Instance(context.Background(), "i-1")
	if !errors.Is(err, ErrNoInstance) {
		t.Errorf("err = %v, want ErrNoInstance", err)
	}
}

func TestInstanceUserNotIn(t *testing.T) {
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(instanceJSON))
	}))

	inst, err := c.Instance(context.Background(), "i-1")
	if err != nil {
		t.Fatal(err)
	}
	if inst.Has("u3") {
		t.Error("Has(u3) = true, want false")
	}
}

func TestInstanceRejectsBadID(t *testing.T) {
	var requests int
	c := testClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write([]byte(instanceJSON))
	}))

	for _, id := range []string{"i/1", "..", "", "i 1"} {
		if _, err := c.Instance(context.Background(), id); err == nil {
			t.Errorf("id %q: err = nil, want an error", id)
		}
	}
	if requests != 0 {
		t.Errorf("requests = %d, want 0", requests)
	}
}
