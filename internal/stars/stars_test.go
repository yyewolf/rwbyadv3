package stars

import (
	"fmt"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins what a star pays and who may claim it.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Star reward")
	b.Rule("box", string(Reward))
	b.Rule("per player", "once")
	b.Rule("per GitHub account", "once")
	b.Rule("min GitHub account age (days)", fmt.Sprint(int(MinAccountAge.Hours()/24)))
	b.Rule("verify link lifetime", LinkLifetime.String())
	rulebook.Check(t, "star_rules", b)
}

func TestCheckAccount(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		created time.Time
		ok      bool
	}{
		{"unknown", time.Time{}, false},
		{"made today", now.Add(-time.Hour), false},
		{"a day short", now.Add(-MinAccountAge + 24*time.Hour), false},
		{"exactly old enough", now.Add(-MinAccountAge), true},
		{"years old", now.AddDate(-3, 0, 0), true},
	} {
		if err := CheckAccount(tc.created, now); (err == nil) != tc.ok {
			t.Errorf("%s: CheckAccount = %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}

func TestPending(t *testing.T) {
	account := "42"
	now := time.Now()
	for _, tc := range []struct {
		name string
		star *models.GithubStar
		ok   bool
	}{
		{"no row", nil, false},
		{"never starred", &models.GithubStar{}, false},
		{"starred, no account", &models.GithubStar{HasStarred: true}, false},
		{"starred before the reward", &models.GithubStar{HasStarred: true, GithubUserID: &account}, true},
		{"already paid", &models.GithubStar{HasStarred: true, GithubUserID: &account, RewardedAt: &now}, false},
	} {
		got, ok := Pending(tc.star)
		if ok != tc.ok || (ok && got != account) {
			t.Errorf("%s: Pending = %q, %v; want ok %v", tc.name, got, ok, tc.ok)
		}
	}
}
