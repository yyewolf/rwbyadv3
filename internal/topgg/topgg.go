// Package topgg reports the bot to its top.gg page: how many servers it is in
// and which commands it has. Votes come the other way, through web/topgg.
package topgg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/disgoorg/disgo/discord"
	sdk "github.com/top-gg-community/go-sdk"

	"github.com/yyewolf/rwbyadv3/internal/env"
)

// Client talks to top.gg as the bot's project.
type Client struct {
	api *sdk.Client
}

// New returns the top.gg client, or nil when this process must not report:
// only the production bot has a top.gg page, so any other mode stays silent
// even when it is handed a token.
func New(cfg *env.Config) *Client {
	if cfg.Mode != env.Prod || cfg.TopGg.Token == "" {
		return nil
	}

	return newClient(cfg.TopGg.Token, nil)
}

// newClient builds the client. A nil transport is the SDK's own, which waits
// out rate limits and retries server errors; the tests pass a fake.
func newClient(token string, transport http.RoundTripper) *Client {
	api := sdk.NewClient(sdk.ClientOptions{Token: token})
	if transport == nil {
		transport = api.HTTPClient.Transport
	}
	api.HTTPClient.Transport = botMetrics{next: transport}

	return &Client{api: api}
}

// PostMetrics reports how many servers and shards the bot runs on.
func (c *Client) PostMetrics(ctx context.Context, servers, shards int) error {
	return c.api.PostMetrics(ctx, sdk.MetricsPayload{ServerCount: servers, ShardCount: shards})
}

// PostCommands replaces the command list on the bot's page.
func (c *Client) PostCommands(ctx context.Context, cmds []discord.SlashCommandCreate) error {
	// Never nil: an empty list must go out as [], not null.
	payload := make([]any, 0, len(cmds))
	for _, cmd := range cmds {
		payload = append(payload, cmd)
	}

	return c.api.PostApplicationCommands(ctx, payload)
}

// botMetrics cuts a metrics body down to the fields of a Discord bot. The SDK
// always sends the counters of servers and Roblox games too, as zeros, and
// top.gg documents a 422 for a payload that is not the project's shape.
type botMetrics struct {
	next http.RoundTripper
}

func (t botMetrics) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body == nil || !strings.HasSuffix(req.URL.Path, "/metrics") {
		return t.next.RoundTrip(req)
	}

	var metrics struct {
		ServerCount int `json:"server_count"`
		ShardCount  int `json:"shard_count"`
	}
	err := json.NewDecoder(req.Body).Decode(&metrics)
	req.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("read the metrics payload: %w", err)
	}
	body, err := json.Marshal(metrics)
	if err != nil {
		return nil, err
	}

	// A RoundTripper may not change the request it is given. GetBody lets the
	// SDK's transport send the body again on a retry.
	out := req.Clone(req.Context())
	out.ContentLength = int64(len(body))
	out.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	out.Body, _ = out.GetBody()

	return t.next.RoundTrip(out)
}
