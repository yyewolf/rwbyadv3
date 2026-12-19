package dungeons

import (
	"testing"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// channelFor picks the server's announcement channel when it set one, and
// keeps the launch channel otherwise.
func TestChannelForPrefersTheAnnouncementChannel(t *testing.T) {
	announcement := "111222333444555666"
	setting := models.DefaultGuildSetting("g")

	setting.NotificationChannelID = &announcement
	if got := channelFor(setting, "999"); got != announcement {
		t.Errorf("channelFor = %q, want the announcement channel", got)
	}

	setting.NotificationChannelID = new(string)
	if got := channelFor(setting, "999"); got != "999" {
		t.Errorf("channelFor with an empty channel = %q, want the launch channel", got)
	}

	setting.NotificationChannelID = nil
	if got := channelFor(setting, "999"); got != "999" {
		t.Errorf("channelFor with no channel = %q, want the launch channel", got)
	}
}

// A finished run is announced in the server's announcement channel when the
// run has a guild and it set one, and in the launch channel otherwise.
func TestDestinationPrefersTheAnnouncementChannel(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()

	announcement := "111222333444555666"
	setting := models.DefaultGuildSetting("g")
	setting.NotificationChannelID = &announcement
	if _, err := db.GuildSettings.Upsert(ctx, setting,
		ant.OnConflict(&models.GuildSettings.GuildID)); err != nil {
		t.Fatal(err)
	}

	t.Run("a guild that set an announcement channel", func(t *testing.T) {
		run := &models.Dungeon{GuildID: "g", ChannelID: "999"}
		ch, err := destination(ctx, db, run)
		if err != nil {
			t.Fatal(err)
		}
		if ch.String() != announcement {
			t.Errorf("destination = %s, want the announcement channel", ch)
		}
	})

	t.Run("a guild without an announcement channel", func(t *testing.T) {
		run := &models.Dungeon{GuildID: "no-channel-guild", ChannelID: "999"}
		ch, err := destination(ctx, db, run)
		if err != nil {
			t.Fatal(err)
		}
		if ch.String() != "999" {
			t.Errorf("destination = %s, want the launch channel", ch)
		}
	})

	t.Run("a run started in a DM", func(t *testing.T) {
		// The guild g has an announcement channel: the DM run must not
		// use it.
		run := &models.Dungeon{GuildID: "", ChannelID: "999"}
		ch, err := destination(ctx, db, run)
		if err != nil {
			t.Fatal(err)
		}
		if ch.String() != "999" {
			t.Errorf("destination = %s, want the launch channel", ch)
		}
	})
}
