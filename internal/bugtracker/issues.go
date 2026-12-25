package bugtracker

import (
	"context"
	"fmt"
	"net/http"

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

func (c *GithubClient) GetTokenUser(token string) (*github.User, error) {
	tempClient, err := github.NewClient(github.WithAuthToken(token))
	if err != nil {
		return nil, err
	}

	i, _, err := tempClient.Users.Get(context.TODO(), "")
	if err != nil {
		return nil, err
	}

	return i, nil
}

func (c *GithubClient) CheckTokenUserStar(token, owner, repo string) (bool, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("https://api.github.com/user/starred/%s/%s", owner, repo), nil)
	if err != nil {
		return false, err
	}
	req.Header.Add("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()

	return response.StatusCode == http.StatusNoContent, nil
}
