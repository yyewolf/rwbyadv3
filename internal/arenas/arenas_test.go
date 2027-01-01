package arenas

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

func TestMaxHealth(t *testing.T) {
	if got := MaxHealth(); got != PoolBase {
		t.Fatalf("MaxHealth() = %d, want %d", got, PoolBase)
	}
}

func TestShouldSpawn(t *testing.T) {
	now := time.Now()

	setting := func(last *time.Time, enabled bool) *models.GuildSetting {
		s := models.DefaultGuildSetting("guild")
		s.ArenasEnabled = enabled
		s.LastArenaAt = last
		return s
	}

	cases := []struct {
		name string
		s    *models.GuildSetting
		roll int
		want bool
	}{
		{name: "toggle off", s: setting(nil, false), roll: 0, want: false},
		{name: "cooldown not over", s: setting(timePtr(now.Add(-4*time.Hour-59*time.Minute)), true), roll: 0, want: false},
		{name: "cooldown over, roll wins", s: setting(timePtr(now.Add(-Cooldown)), true), roll: 1, want: true},
		{name: "cooldown over, roll loses", s: setting(timePtr(now.Add(-Cooldown)), true), roll: 2, want: false},
		{name: "never ran, roll wins", s: setting(nil, true), roll: 1, want: true},
		{name: "never ran, roll loses", s: setting(nil, true), roll: 50, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShouldSpawn(tc.s, now, tc.roll, false); got != tc.want {
				t.Fatalf("ShouldSpawn(roll=%d) = %v, want %v", tc.roll, got, tc.want)
			}
		})
	}
}

func timePtr(t time.Time) *time.Time { return &t }

func TestShares(t *testing.T) {
	fights := []*models.PveFight{
		{PlayerID: "a", BossDamage: 2000},
		{PlayerID: "b", BossDamage: 1400},
		{PlayerID: "c", BossDamage: 50},
	}

	shares := Shares(fights, 3500)
	if len(shares) != 2 {
		t.Fatalf("%d shares, want 2: %+v", len(shares), shares)
	}

	a, b := shares[0], shares[1]
	if a.PlayerID != "a" || a.Liens != 671 || !a.Top || a.Damage != 2000 {
		t.Fatalf("share a = %+v, want player a, 671 liens, top", a)
	}
	if b.PlayerID != "b" || b.Liens != 500 || b.Top || b.Damage != 1400 {
		t.Fatalf("share b = %+v, want player b, 500 liens, not top", b)
	}
}

func TestSharesEmpty(t *testing.T) {
	if shares := Shares(nil, 3500); len(shares) != 0 {
		t.Fatalf("Shares(nil) = %+v, want none", shares)
	}
	if shares := Shares([]*models.PveFight{{PlayerID: "a", BossDamage: 100}}, 0); len(shares) != 0 {
		t.Fatalf("Shares(max=0) = %+v, want none", shares)
	}
}

// TestShouldSpawnDuringAHunt: a community hunt shortens the cooldown and
// raises the chance.
func TestShouldSpawnDuringAHunt(t *testing.T) {
	now := time.Now()
	last := now.Add(-HuntCooldown)
	s := models.DefaultGuildSetting("guild")
	s.LastArenaAt = &last
	if ShouldSpawn(s, now, 0, false) || !ShouldSpawn(s, now, HuntSpawnChancePct-1, true) || ShouldSpawn(s, now, HuntSpawnChancePct, true) {
		t.Error("the hunt pace is not applied")
	}
}
