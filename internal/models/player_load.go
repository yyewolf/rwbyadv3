package models

import (
	"context"
	"errors"
	"fmt"

	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
)

// ErrNoPlayer is returned by LoadPlayer when the user has no player yet.
var ErrNoPlayer = errors.New("player not found")

// PlayerLoad shapes how LoadPlayer loads a player: which relations to include.
type PlayerLoad func(*ant.Query[Player]) *ant.Query[Player]

func WithGithubStars(q *ant.Query[Player]) *ant.Query[Player] {
	return q.IncludeOne(&Players.GithubStar)
}

func WithCards(q *ant.Query[Player]) *ant.Query[Player] {
	return q.Include(&Players.Cards, func(q *ant.Query[Card]) *ant.Query[Card] {
		return q.OrderBy(&Cards.Position).
			IncludeOne(&Cards.Stats).
			IncludeOne(&Cards.Type)
	})
}

func WithAuctions(q *ant.Query[Player]) *ant.Query[Player] {
	return q.Include(&Players.Auctions, func(q *ant.Query[Auction]) *ant.Query[Auction] {
		return q.IncludeOne(&Auctions.Card, cardDetails)
	})
}

func WithLootBoxes(q *ant.Query[Player]) *ant.Query[Player] {
	return q.Include(&Players.Lootboxes)
}

func WithSelectedCard(q *ant.Query[Player]) *ant.Query[Player] {
	return q.IncludeOne(&Players.SelectedCard, cardDetails)
}

func WithLimits(q *ant.Query[Player]) *ant.Query[Player] {
	return q.IncludeOne(&Players.Limits)
}

func WithDungeons(q *ant.Query[Player]) *ant.Query[Player] {
	return q.Include(&Players.Dungeons)
}

func WithDaily(q *ant.Query[Player]) *ant.Query[Player] {
	return q.IncludeOne(&Players.Daily)
}

// cardDetails loads what a card needs to be shown: its type and stats.
func cardDetails(q *ant.Query[Card]) *ant.Query[Card] {
	return q.IncludeOne(&Cards.Type).IncludeOne(&Cards.Stats)
}

// LoadPlayer loads the player of a Discord user, shaped by the options.
// It returns ErrNoPlayer when the user has not run /begin yet.
func (db *DB) LoadPlayer(ctx context.Context, userID snowflake.ID, opts ...PlayerLoad) (*Player, error) {
	query := db.Players.Where(ant.Eq(&Players.ID, userID.String()))
	for _, opt := range opts {
		query = opt(query)
	}

	player, err := query.Single(ctx)
	if err != nil {
		if IsNotFound(err) {
			return nil, ErrNoPlayer
		}
		return nil, fmt.Errorf("load player: %w", err)
	}

	return player, nil
}
