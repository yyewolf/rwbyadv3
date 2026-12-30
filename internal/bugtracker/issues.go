package bugtracker

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/yyewolf/rwbyadv3/internal/env"
)

type GithubClient struct {
	config *env.Config
	client *github.Client
}

func NewGithubClient(config *env.Config) (*GithubClient, error) {
	c, err := github.NewClient(github.WithAuthToken(config.Github.Token))
	if err != nil {
		return nil, err
	}

	return &GithubClient{
		config: config,
		client: c,
	}, nil
}

type NewIssueParams struct {
	Title       string
	Description string
}

func (c *GithubClient) NewGithubIssue(params NewIssueParams) (*github.Issue, error) {
	issue := github.CreateIssueRequest{
		Title: params.Title,
		Body:  &params.Description,
	}

	i, _, err := c.client.Issues.Create(context.TODO(), c.config.Github.Username, c.config.Github.Repository, issue)
	if err != nil {
		return nil, err
	}

	return i, nil
}

func (c *GithubClient) GetTokenUser(ctx context.Context, token string) (*github.User, error) {
	tempClient, err := github.NewClient(github.WithAuthToken(token))
	if err != nil {
		return nil, err
	}

	i, _, err := tempClient.Users.Get(ctx, "")
	if err != nil {
		return nil, err
	}

	return i, nil
}

// starClient bounds the star check, so a slow GitHub cannot hold the
// callback open.
var starClient = &http.Client{Timeout: 10 * time.Second}

// CheckTokenUserStar reports whether the token's user starred owner/repo.
// GitHub answers 204 for a star and 404 for none; any other answer (an
// expired token, a rate limit) is an error, never a "not starred".
func (c *GithubClient) CheckTokenUserStar(ctx context.Context, token, owner, repo string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("https://api.github.com/user/starred/%s/%s", url.PathEscape(owner), url.PathEscape(repo)), nil)
	if err != nil {
		return false, err
	}
	req.Header.Add("Authorization", "Bearer "+token)
	req.Header.Add("Accept", "application/vnd.github+json")
	response, err := starClient.Do(req)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("github star check: unexpected status %d", response.StatusCode)
	}
}
