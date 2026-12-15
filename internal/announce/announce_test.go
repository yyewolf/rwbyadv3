package announce

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

type sentMessage struct {
	channelID       snowflake.ID
	content         string
	allowedMentions *discord.AllowedMentions
}

// fakeSender records what the bot would have posted.
type fakeSender struct {
	messages []sentMessage
	err      error
}

func (f *fakeSender) CreateMessage(channelID snowflake.ID, msg discord.MessageCreate, _ ...rest.RequestOpt) (*discord.Message, error) {
	f.messages = append(f.messages, sentMessage{
		channelID:       channelID,
		content:         msg.Content,
		allowedMentions: msg.AllowedMentions,
	})
	if f.err != nil {
		return nil, f.err
	}
	return &discord.Message{ID: snowflake.New(time.Now())}, nil
}

// fakeSettings serves one guild setting row, or an error.
type fakeSettings struct {
	setting *models.GuildSetting
	err     error
	got     string
}

func (f *fakeSettings) GuildSettingFor(_ context.Context, guildID string) (*models.GuildSetting, error) {
	f.got = guildID
	if f.err != nil {
		return nil, f.err
	}
	return f.setting, nil
}

// announcementChannel is a parseable announcement channel id; a var so the
// tests can hand the settings a pointer to it.
var announcementChannel = "123456789012345678"

func TestPostAnnouncesWhenOn(t *testing.T) {
	on := func(guildID string) *models.GuildSetting {
		s := models.DefaultGuildSetting(guildID)
		s.MarketAnnouncements = true
		s.NotificationChannelID = &announcementChannel
		return s
	}

	t.Run("posts to the announcement channel", func(t *testing.T) {
		sender := &fakeSender{}
		settings := &fakeSettings{setting: on("g")}

		post(t.Context(), sender, settings, "g", discord.NewMessageCreate().WithContent("hello"))

		if len(sender.messages) != 1 {
			t.Fatalf("posted %d messages, want 1", len(sender.messages))
		}
		if got := sender.messages[0].channelID.String(); got != announcementChannel {
			t.Errorf("channel = %s, want %s", got, announcementChannel)
		}
		if got := sender.messages[0].content; got != "hello" {
			t.Errorf("content = %q, want %q", got, "hello")
		}
	})

	t.Run("nothing pings", func(t *testing.T) {
		sender := &fakeSender{}
		settings := &fakeSettings{setting: on("g")}

		post(t.Context(), sender, settings, "g",
			discord.NewMessageCreate().WithContent("hi <@42>"))

		if len(sender.messages) != 1 {
			t.Fatal("no message posted")
		}
		// An empty AllowedMentions is the builder's "mention nobody".
		mentions := sender.messages[0].allowedMentions
		if mentions == nil || len(mentions.Parse) != 0 || mentions.RepliedUser {
			t.Errorf("allowed mentions = %+v, want none", mentions)
		}
	})
}

func TestPostNoopCases(t *testing.T) {
	// setting builds the default row of a server, with an optional
	// announcement channel.
	setting := func(channelID *string, announcements bool) *models.GuildSetting {
		s := models.DefaultGuildSetting("g")
		s.MarketAnnouncements = announcements
		s.NotificationChannelID = channelID
		return s
	}
	off := &fakeSettings{setting: setting(nil, false)}
	offNoChannel := &fakeSettings{setting: setting(nil, true)}
	offEmptyChannel := &fakeSettings{setting: setting(new(string), true)}
	badChannel := &fakeSettings{setting: setting(new(string), true)}
	*badChannel.setting.NotificationChannelID = "not-a-snowflake"

	tests := []struct {
		name     string
		settings *fakeSettings
	}{
		{"toggle off", off},
		{"toggle on without a channel", offNoChannel},
		{"toggle on with an empty channel", offEmptyChannel},
		{"unparsable channel", badChannel},
		{"settings lookup fails", &fakeSettings{err: errors.New("boom")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender := &fakeSender{}
			post(t.Context(), sender, tt.settings, "g", discord.NewMessageCreate().WithContent("hello"))
			if len(sender.messages) != 0 {
				t.Errorf("posted %d messages, want none", len(sender.messages))
			}
		})
	}

	t.Run("a sender error is swallowed", func(t *testing.T) {
		sender := &fakeSender{err: errors.New("discord is down")}
		settings := &fakeSettings{setting: setting(&announcementChannel, true)}
		post(t.Context(), sender, settings, "g", discord.NewMessageCreate().WithContent("hello"))
		if len(sender.messages) != 1 {
			t.Fatal("the post never reached the sender")
		}
	})
}

func TestMarketNoopCases(t *testing.T) {
	msg := discord.NewMessageCreate().WithContent("hello")

	t.Run("a nil guild is a DM start", func(t *testing.T) {
		// A nil client would panic below the guard, so a nil deps with a
		// nil guild must return before touching it.
		Market(t.Context(), nil, nil, msg)
	})

	t.Run("a nil client is a dry run", func(t *testing.T) {
		guild := "g"
		Market(t.Context(), &deps.Deps{}, &guild, msg)
	})
}
