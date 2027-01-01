package env

import (
	"strings"

	"github.com/disgoorg/snowflake/v2"
)

type Config struct {
	Mode Mode `env:"MODE" envDefault:"unset"`

	// AdminIDs is the comma-separated list of Discord user ids allowed to
	// use the administration panel at /admin/.
	AdminIDs []string `env:"ADMIN_IDS" envSeparator:"," envDefault:""`

	// Database
	Database struct {
		Host     string `env:"HOST" envDefault:"localhost"`
		Port     string `env:"PORT" envDefault:"5432"`
		User     string `env:"USER" envDefault:""`
		Pass     string `env:"PASS" envDefault:""`
		Database string `env:"DATABASE" envDefault:"rwby"`
	} `envPrefix:"DB_"`

	// Discord
	Discord struct {
		Token string       `env:"TOKEN" envDefault:""`
		AppID snowflake.ID `env:"APP_ID" envDefault:""`

		App struct {
			ClientID     string `env:"CLIENT_ID" envDefault:""`
			ClientSecret string `env:"CLIENT_SECRET" envDefault:""`
			BaseURI      string `env:"BASE_URI" envDefault:""`

			// PublicKey is the application's Discord public key (hex),
			// which signs every request of the Discord proxy: the Activity
			// API verifies it.
			PublicKey string `env:"PUBLIC_KEY" envDefault:""`
		} `envPrefix:"APP_"`
	} `envPrefix:"DISCORD_"`

	// Github
	Github struct {
		Token      string `env:"TOKEN" envDefault:""`
		Username   string `env:"USERNAME" envDefault:""`
		Repository string `env:"REPOSITORY" envDefault:""`

		App struct {
			ClientID     string `env:"CLIENT_ID" envDefault:""`
			ClientSecret string `env:"CLIENT_SECRET" envDefault:""`
			BaseURI      string `env:"BASE_URI" envDefault:""`
		} `envPrefix:"APP_"`
	} `envPrefix:"GITHUB_"`

	// Web
	Web struct {
		Port string `env:"PORT" envDefault:"8080"`
	} `envPrefix:"WEB_"`

	// TopGG
	TopGg struct {
		// The `whs_` secret of the top.gg v1 webhook, which signs every delivery.
		WebhookSecret string `env:"WEBHOOK_SECRET"`
		Url           string `env:"URL"`
		// Token is the project's v1 API token: the bot reports its server
		// count and commands with it, in prod only.
		Token string `env:"TOKEN" envDefault:""`
	} `envPrefix:"TOPGG_"`

	// Comeback
	Comeback struct {
		// Total is how many servers may get the "we are back" post overall
		// (internal/comeback). Zero, the default, posts nothing; lowering
		// it stops the posts.
		Total int `env:"TOTAL" envDefault:"0"`
		// PerDay is how many servers get it a day, one at a time and 500
		// at most. Zero pauses the posts.
		PerDay int `env:"PER_DAY" envDefault:"50"`
	} `envPrefix:"COMEBACK_"`

	// App parameters
	App struct {
		CardsLocation string `env:"CARDS_LOCATION" envDefault:"/cards/yml"`
		BotColor      int    `env:"BOT_COLOR" envDefault:"3859607"`
		// BackpackSize is how many cards each backpack level holds.
		BackpackSize int    `env:"BACKPACK_SIZE" envDefault:"40"`
		BaseURI      string `env:"BASE_URI" envDefault:""`

		// Version is the release the bot was deployed as (e.g. 1.2.0-rc.3).
		// The chart injects it from its appVersion, which CI stamps with the
		// image tag; local runs leave it empty.
		Version string `env:"VERSION" envDefault:""`
	} `envPrefix:"APP_"`
}

func Get() *Config {
	return &cfg
}

// IsAdmin reports whether a Discord user id is a bot administrator, as
// configured through the ADMIN_IDS environment variable. Surrounding spaces
// around ids are ignored, and empty entries never match.
func (c *Config) IsAdmin(userID string) bool {
	if userID == "" {
		return false
	}

	for _, id := range c.AdminIDs {
		if strings.TrimSpace(id) == userID {
			return true
		}
	}

	return false
}
