package activity

import (
	"context"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"golang.org/x/oauth2"
)

// OAuth is what the Activity needs from Discord: trade the SDK's
// authorization code for an access token, then read the user it belongs to.
type OAuth interface {
	Exchange(ctx context.Context, code string) (accessToken string, err error)
	User(ctx context.Context, accessToken string) (OAuthUser, error)
}

// OAuthUser is the Discord user an access token belongs to: the id, and the
// name a new player starts under.
type OAuthUser struct {
	ID       string
	Username string
}

type discordOAuth struct {
	cfg *oauth2.Config

	// deps keeps the Discord REST client, read at call time: the web app
	// can be built before the bot client exists.
	deps *deps.Deps
}

// NewDiscordOAuth backs OAuth with Discord's token endpoint and REST API.
// The config has no redirect URL: the token exchange sends no redirect_uri,
// the code comes from the SDK's authorize call inside the iframe.
func NewDiscordOAuth(d *deps.Deps) OAuth {
	return &discordOAuth{
		cfg: &oauth2.Config{
			ClientID:     d.Config.Discord.App.ClientID,
			ClientSecret: d.Config.Discord.App.ClientSecret,
			Scopes:       []string{"identify"},
			Endpoint: oauth2.Endpoint{
				AuthURL:  "https://discord.com/oauth2/authorize",
				TokenURL: "https://discord.com/api/oauth2/token",
			},
		},
		deps: d,
	}
}

func (o *discordOAuth) Exchange(ctx context.Context, code string) (string, error) {
	token, err := o.cfg.Exchange(ctx, code)
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

func (o *discordOAuth) User(ctx context.Context, accessToken string) (OAuthUser, error) {
	user, err := o.deps.Client.Rest.GetCurrentUser(accessToken)
	if err != nil {
		return OAuthUser{}, err
	}
	return OAuthUser{ID: user.ID.String(), Username: user.Username}, nil
}
