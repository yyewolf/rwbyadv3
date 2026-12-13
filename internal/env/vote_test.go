package env

import "testing"

func TestVoteURL(t *testing.T) {
	var c Config
	c.Discord.AppID = 375700234120200194
	if got, want := c.VoteURL(), "https://top.gg/bot/375700234120200194/vote"; got != want {
		t.Errorf("default: got %q, want %q", got, want)
	}

	c.TopGg.Url = "https://top.gg/bot/1/vote"
	if got := c.VoteURL(); got != c.TopGg.Url {
		t.Errorf("override: got %q", got)
	}
}
