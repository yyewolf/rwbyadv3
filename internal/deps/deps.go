package deps

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/riverqueue/river"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/bugtracker"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/market"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/monitor"
	"github.com/yyewolf/rwbyadv3/internal/pulls"
	"github.com/yyewolf/rwbyadv3/internal/trades"
)

type Deps struct {
	// Rand is the one random source every live roll draws from: loot,
	// card stats and picks. app.New builds it locked, so commands, workers
	// and web handlers roll it at once; tests pass a seeded one.
	Rand lootkit.Source

	DB      *models.DB
	Client  *bot.Client
	Events  *events.Bus
	Jobs    *jobs.Client
	Workers *river.Workers
	Github  *bugtracker.GithubClient
	Config  *env.Config

	// The Activity instance client asks Discord where an Activity runs: the
	// arena hub and the settings screen both resolve their guild through
	// it. Nil (tests) makes every real instance lookup fail.
	Instances *activities.Client

	// The compiled duel card library, built once at startup.
	DuelLib *duel.Library

	// The trade service, shared by the bot commands and the web handlers.
	Trades *trades.Service

	// The market, shared the same way.
	Market *market.Service

	// The arena service, shared by the bot commands and the game module
	// the same way.
	Arenas *arenas.Service

	// The usage monitor: commands, the Activity API and activity launches
	// count through it, and a flusher writes the batches out. Nil (tests)
	// makes every call a no-op.
	Monitor *monitor.Usage

	// The public stats feed behind the /stats page, built and loaded once
	// at startup. Nil (tests) makes Publish a no-op.
	Pulls *pulls.Feed

	// command mentions, replaced whole by each command sync while
	// interactions read them
	commandMentions atomic.Pointer[map[string]string]

	// botIcon is the bot's avatar, read from Discord by the first footer.
	botIconMu sync.Mutex
	botIcon   string
}

func (d *Deps) CommandMention(c string) string {
	m := d.commandMentions.Load()
	if m == nil {
		return ""
	}
	return (*m)[c]
}

func (d *Deps) SetCommandMentions(m map[string]string) {
	d.commandMentions.Store(&m)
}

// Footer is the footer of the bot's embeds. It goes without the bot's avatar
// while Discord will not say what it is, and the next footer asks again.
func (d *Deps) Footer() *discord.EmbedFooter {
	return &discord.EmbedFooter{
		Text:    "Made by Yewolf - Support: https://discord.gg/adJGyVxv7H",
		IconURL: d.botIconURL(),
	}
}

func (d *Deps) botIconURL() string {
	d.botIconMu.Lock()
	defer d.botIconMu.Unlock()

	if d.botIcon == "" {
		usr, err := d.Client.Rest.GetCurrentUser("")
		if err != nil {
			slog.Warn("could not read the bot's avatar", "err", err)
			return ""
		}
		d.botIcon = usr.EffectiveAvatarURL()
	}
	return d.botIcon
}
