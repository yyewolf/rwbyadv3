package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInviteURL(t *testing.T) {
	if got, want := inviteURL("375700234120200194"), "https://discord.com/oauth2/authorize?client_id=375700234120200194&scope=bot+applications.commands"; got != want {
		t.Errorf("inviteURL() = %q, want %q", got, want)
	}
}

func TestInviteHandler(t *testing.T) {
	app := &WebApp{}
	recorder := httptest.NewRecorder()
	app.inviteHandler()(recorder, httptest.NewRequest(http.MethodGet, "/invite", nil))

	if recorder.Code != http.StatusTemporaryRedirect {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusTemporaryRedirect)
	}
	if got := recorder.Header().Get("Location"); got != "/" {
		t.Errorf("Location = %q, want %q", got, "/")
	}
}
