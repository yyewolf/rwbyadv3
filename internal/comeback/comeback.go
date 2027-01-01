// Package comeback tells the servers that kept the bot through its years
// offline that the game is back: one silent message per server, ever. Only
// servers where nobody plays yet get it, a few at a time.
package comeback

import (
	"time"

	"github.com/disgoorg/disgo/discord"

	"github.com/yyewolf/rwbyadv3/internal/activities"
)

const (
	// maxPerDay bounds the pace: a typo in the setting must not send
	// everything at once.
	maxPerDay = 500

	// refusalsPerRun bounds how many servers one run may try: one that
	// refuses the message makes room for the next, but a bot refused
	// everywhere must not hammer Discord.
	refusalsPerRun = 5

	// newsURL is the full announcement.
	newsURL = "https://top.gg/bot/602105650968920094/announcements/926792318515560448"
)

// launch is when v3 opened to everyone. A server that added the bot since
// knows the game is back.
var launch = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)

// Every is how long the job waits between two servers to reach perDay posts
// a day, which must be positive. Posts are spread out so a message that
// lands badly can be stopped before most servers saw it.
func Every(perDay int) time.Duration {
	return 24 * time.Hour / time.Duration(min(perDay, maxPerDay))
}

// Message is the post. It pings no one and sends no push notification.
func Message() discord.MessageCreate {
	return discord.NewMessageCreate().
		WithContent("**RWBY Adventures is back!** Rebuilt from scratch, playable right inside Discord.\n"+
			"-# This is a one time message.").
		AddActionRow(
			discord.NewPrimaryButton("Play", activities.PlayButtonID),
			discord.NewLinkButton("What's new", newsURL),
		).
		WithAllowedMentions(&discord.AllowedMentions{}).
		WithSuppressNotifications(true)
}
