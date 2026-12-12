package interfaces

import (
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/riverqueue/river"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/jobs"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/repo"
)

type App interface {
	Start()
	Shutdown() error

	// Getter
	Config() *env.Config
	Handler() *handler.Mux
	Client() *bot.Client
	Events() *events.Bus
	Db() *models.DB

	// Jobs
	Jobs() *jobs.Client
	Workers() *river.Workers

	// Commands
	CommandMention(c string) string

	// Embeds
	Footer() *discord.EmbedFooter

	// Github
	// NewGithubIssue(params repo.NewIssueParams) (*github.Issue, error)
	Github() *repo.GithubClient
}
