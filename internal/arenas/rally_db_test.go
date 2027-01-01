package arenas

import (
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestRally: a hunt's boss ignores the cooldown, and nothing else.
func TestRally(t *testing.T) {
	d := newTestEnv(t)
	channel := "123456789012345678"
	ago := func(a time.Duration) *time.Time { at := time.Now().Add(-a); return &at }
	for i, c := range []struct {
		name    string
		channel *string
		on      bool
		last    *time.Time
		want    bool
	}{
		{"in the cooldown", &channel, true, ago(time.Hour), true},
		{"never had one", &channel, true, nil, true},
		{"one may still run", &channel, true, ago(time.Minute), false},
		{"arenas off", &channel, false, nil, false},
		{"no channel", nil, true, nil, false},
	} {
		guild := (snowflake.New(time.Now()) + snowflake.ID(i)).String()
		s := models.DefaultGuildSetting(guild)
		s.NotificationChannelID, s.ArenasEnabled, s.LastArenaAt = c.channel, c.on, c.last
		if err := d.DB.SaveGuildSetting(t.Context(), s); err != nil {
			t.Fatal(err)
		}
		a, err := d.svc.Rally(t.Context(), guild)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if (a != nil) != c.want {
			t.Errorf("%s: spawned %v, want %v", c.name, a != nil, c.want)
		}
		_, _ = d.DB.Arenas.Where(ant.Eq(&models.Arenas.GuildID, guild)).Delete(t.Context())
		_, _ = d.DB.GuildSettings.Where(ant.Eq(&models.GuildSettings.GuildID, guild)).Delete(t.Context())
	}
}
