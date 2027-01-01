package models

import (
	"context"
	"time"
	"uuid"

	"github.com/skudra-go/ant"
)

// HuntStatus is where a community hunt is in its life.
type HuntStatus string

const (
	HuntScheduled HuntStatus = "scheduled"
	HuntVoting    HuntStatus = "voting"
	HuntRunning   HuntStatus = "hunting"
	HuntFinished  HuntStatus = "finished"
	HuntCanceled  HuntStatus = "canceled"
)

// Hunt is a community event: players vote for the held back teams they want,
// then every arena won in any server counts towards shared goals. Each goal
// reached releases the next team of the vote.
type Hunt struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	Name   string
	Status HuntStatus

	// HomeGuildID is the server that gets a boss every day of the hunt.
	HomeGuildID string

	// Teams is the ballot: names of sets whose cards are held back.
	Teams ant.JSON[[]string]
	// Goals are how many won arenas each release takes, in rising order.
	// There are as many winners of the vote as goals.
	Goals ant.JSON[[]int]
	// Ranking is the teams the vote picked, most wanted first; empty until
	// the vote closes. Goal i releases Ranking[i].
	Ranking ant.JSON[[]string]
	// Reached is how many goals were met.
	Reached int

	// The vote runs from StartsAt to VoteEndsAt, the hunt from there to
	// EndsAt.
	StartsAt   time.Time
	VoteEndsAt time.Time
	EndsAt     time.Time

	// RalliedAt is when bosses were last sent out.
	RalliedAt *time.Time
}

func (Hunt) Configure(b *ant.ModelBuilder[Hunt]) {
	b.Table("hunts")
	ant.GenerateKey(b, &Hunts.ID, uuid.New)
}

// HuntVote is one player's ballot in a hunt. Voting again replaces it.
type HuntVote struct {
	HuntID    uuid.UUID
	PlayerID  string
	CreatedAt time.Time
	UpdatedAt time.Time

	Teams ant.JSON[[]string]
}

func (HuntVote) Configure(b *ant.ModelBuilder[HuntVote]) {
	b.Table("hunt_votes")
	b.CompositeKey(ant.F(&HuntVotes.HuntID), ant.F(&HuntVotes.PlayerID))
}

// CardRelease puts a card its file holds back (lootable: false) in the boxes,
// with its variants, without a deploy.
type CardRelease struct {
	CardID     string
	ReleasedAt time.Time
}

func (CardRelease) Configure(b *ant.ModelBuilder[CardRelease]) {
	b.Table("card_releases")
	b.Key(&CardReleases.CardID)
}

// HuntOn reports whether arenas count towards a hunt at now.
func (db *DB) HuntOn(ctx context.Context, now time.Time) (bool, error) {
	return db.Hunts.Where(
		ant.Eq(&Hunts.Status, HuntRunning),
		ant.Gt(&Hunts.EndsAt, now),
	).Exists(ctx)
}
