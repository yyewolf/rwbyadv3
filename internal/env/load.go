package env

import (
	"fmt"
	"log/slog"

	"github.com/yyewolf/rwbyadv3/internal/values"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

var cfg Config

func Load() (*Config, error) {
	_ = godotenv.Load()

	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("failed to load env: %w", err)
	}

	switch cfg.Mode {
	case values.Dev, values.Preprod, values.Prod:
	default:
		return nil, fmt.Errorf("MODE is not set, be sure to have a .env file or set the environment variables")
	}

	return &cfg, nil
}

func (c *Config) LogLevel() slog.Level {
	switch c.Mode {
	case values.Dev, values.Preprod:
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}

// VoteURL is the bot's top.gg vote page: TOPGG_URL, or the standard page for
// the Discord application when it is not set.
func (c *Config) VoteURL() string {
	if c.TopGg.Url != "" {
		return c.TopGg.Url
	}

	return fmt.Sprintf("https://top.gg/bot/%s/vote", c.Discord.AppID)
}
