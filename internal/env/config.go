package env

import (
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

type Config struct {
	Mode values.Mode `env:"MODE" envDefault:"unset"`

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
	} `envPrefix:"TOPGG_"`

	// App parameters
	App struct {
		CardsLocation string `env:"CARDS_LOCATION" envDefault:"/cards/yml"`
		BotColor      int    `env:"BOT_COLOR" envDefault:"3859607"`
		BackpackSize  int    `env:"BACKPACK_SIZE" envDefault:"20"`
		BaseURI       string `env:"BASE_URI" envDefault:""`
	} `envPrefix:"APP_"`
}

func Get() *Config {
	return &cfg
}
