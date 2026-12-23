package deps

import (
	"errors"
	"testing"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
)

// flakyRest refuses the first read of the bot's user, then answers.
type flakyRest struct {
	rest.Rest
	calls int
}

func (r *flakyRest) GetCurrentUser(string, ...rest.RequestOpt) (*discord.OAuth2User, error) {
	r.calls++
	if r.calls == 1 {
		return nil, errors.New("discord is down")
	}
	return &discord.OAuth2User{User: discord.User{ID: 1, Discriminator: "0"}}, nil
}

func TestFooterSurvivesDiscordFailing(t *testing.T) {
	r := &flakyRest{}
	d := &Deps{Client: &bot.Client{Rest: r}}

	if f := d.Footer(); f.IconURL != "" || f.Text == "" {
		t.Errorf("footer while Discord fails = %+v, want the text alone", f)
	}
	if f := d.Footer(); f.IconURL == "" {
		t.Error("the footer never recovered its icon")
	}
	d.Footer()
	if r.calls != 2 {
		t.Errorf("%d reads of the bot's user, want 2: the icon is kept", r.calls)
	}
}
