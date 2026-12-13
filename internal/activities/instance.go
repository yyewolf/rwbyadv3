// Package activities asks Discord about the Activity instances of its
// embedded app, so the server can trust where a player really is.
package activities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

// ErrNoInstance is returned when Discord has no live activity instance with
// the given id.
var ErrNoInstance = errors.New("activities: no such activity instance")

// instanceIDPattern is the shape of a Discord activity instance id. Anything
// else is refused before it reaches the request URL.
var instanceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var defaultHTTP = &http.Client{Timeout: 5 * time.Second}

// Instance is one Activity instance as Discord sees it: where it runs and
// who is in it.
type Instance struct {
	ID        string
	GuildID   string
	ChannelID string
	Users     []string
}

// Has reports whether the user is among the instance's users.
func (i *Instance) Has(userID string) bool {
	for _, u := range i.Users {
		if u == userID {
			return true
		}
	}
	return false
}

// Client is a minimal Discord API client for activity instances.
type Client struct {
	BaseURL string
	AppID   string
	Token   string
	HTTP    *http.Client
}

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return "https://discord.com/api/v10"
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return defaultHTTP
}

// Instance loads one activity instance by id. An unknown id gives
// ErrNoInstance; a malformed id is refused without a request.
func (c *Client) Instance(ctx context.Context, instanceID string) (*Instance, error) {
	if !instanceIDPattern.MatchString(instanceID) {
		return nil, fmt.Errorf("activities: invalid instance id %q", instanceID)
	}

	endpoint := fmt.Sprintf("%s/applications/%s/activity-instances/%s", c.baseURL(), c.AppID, url.PathEscape(instanceID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bot "+c.Token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNoInstance
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, fmt.Errorf("activities: GET instance: unexpected status %s", resp.Status)
	}

	var body struct {
		InstanceID string `json:"instance_id"`
		Location   struct {
			GuildID   string `json:"guild_id"`
			ChannelID string `json:"channel_id"`
		} `json:"location"`
		Users []string `json:"users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("activities: decode instance: %w", err)
	}

	return &Instance{
		ID:        body.InstanceID,
		GuildID:   body.Location.GuildID,
		ChannelID: body.Location.ChannelID,
		Users:     body.Users,
	}, nil
}
