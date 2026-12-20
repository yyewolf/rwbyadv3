// Package views shapes models for the web API. The JSON keeps the shape
// the frontend was written against: snake_case fields, relations under
// "edges", zero values left out, and each role seeing only its fields.
package views

import (
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Role says whose eyes a view is for.
type Role int

const (
	// Public is anyone.
	Public Role = iota
	// Self is the owner of the data.
	Self
)

type Player struct {
	ID                        string      `json:"id,omitzero"`
	Username                  string      `json:"username,omitzero"`
	Liens                     int64       `json:"liens,omitzero"`
	LiensInAuction            int64       `json:"liens_in_auction,omitzero"`
	Level                     int64       `json:"level,omitzero"`
	ExperiencePoints          int64       `json:"experience_points,omitzero"`
	ExperiencePointsThreshold int64       `json:"experience_points_threshold,omitzero"`
	BackpackLevel             int64       `json:"backpack_level,omitzero"`
	BackpackReservedSlots     int64       `json:"backpack_reserved_slots,omitzero"`
	SelectedCardID            *uuid.UUID  `json:"selected_card_id,omitzero"`
	Edges                     PlayerEdges `json:"edges,omitzero"`
}

type PlayerEdges struct {
	SelectedCard *Card `json:"selected_card,omitzero"`
}

func PlayerAs(p *models.Player, role Role) *Player {
	if p == nil {
		return nil
	}
	v := &Player{Edges: PlayerEdges{SelectedCard: CardAs(p.SelectedCard, role)}}
	if role == Self {
		v.Username = p.Username
		v.Liens = p.Liens
		v.LiensInAuction = p.LiensInAuction
		v.Level = p.Level
		v.ExperiencePoints = p.ExperiencePoints
		v.ExperiencePointsThreshold = p.ExperiencePointsThreshold
		v.BackpackLevel = p.BackpackLevel
		v.BackpackReservedSlots = p.BackpackReservedSlots
		v.SelectedCardID = p.SelectedCardID
	} else {
		v.ID = p.ID
	}
	return v
}

type CardType struct {
	ID         string            `json:"id,omitzero"`
	Name       string            `json:"name,omitzero"`
	Categories []string          `json:"categories,omitzero"`
	Credits    map[string]string `json:"credits,omitzero"`
}

func CardTypeAs(t *models.CardType) *CardType {
	if t == nil {
		return nil
	}
	return &CardType{ID: t.ID, Name: t.Name, Categories: t.Categories, Credits: t.Credits}
}

type Card struct {
	ID                        uuid.UUID `json:"id,omitzero"`
	PlayerID                  string    `json:"player_id,omitzero"`
	CardType                  string    `json:"card_type,omitzero"`
	Position                  float64   `json:"position,omitzero"`
	Available                 bool      `json:"available,omitzero"`
	Level                     int64     `json:"level,omitzero"`
	ExperiencePoints          int64     `json:"experience_points,omitzero"`
	ExperiencePointsThreshold int64     `json:"experience_points_threshold,omitzero"`
	Rarity                    int       `json:"rarity,omitzero"`
	Buffs                     int       `json:"buffs,omitzero"`
	IndividualValue           float64   `json:"individual_value,omitzero"`
	// EffortValue is the card's EV as a decimal: the stored centi-EV / 100.
	EffortValue float64   `json:"effort_value,omitzero"`
	Edges       CardEdges `json:"edges,omitzero"`
}

type CardEdges struct {
	OwnedBy *Player   `json:"owned_by,omitzero"`
	Type    *CardType `json:"type,omitzero"`
}

func CardAs(c *models.Card, role Role) *Card {
	if c == nil {
		return nil
	}
	v := &Card{
		ID:              c.ID,
		CardType:        c.CardType,
		Level:           c.Level,
		Rarity:          c.Rarity,
		Buffs:           c.Buffs,
		IndividualValue: c.IndividualValue,
		EffortValue:     c.EV(),
		Edges: CardEdges{
			OwnedBy: PlayerAs(c.OwnedBy, role),
			Type:    CardTypeAs(c.Type),
		},
	}
	if role == Self {
		v.PlayerID = c.PlayerID
		v.Position = c.Position
		v.Available = c.Available
		v.ExperiencePoints = c.ExperiencePoints
		v.ExperiencePointsThreshold = c.ExperiencePointsThreshold
	}
	return v
}

func CardsAs(cs []*models.Card, role Role) []*Card {
	return list(cs, func(c *models.Card) *Card { return CardAs(c, role) })
}

type AuctionBid struct {
	ID        uuid.UUID       `json:"id,omitzero"`
	AuctionID uuid.UUID       `json:"auction_id,omitzero"`
	Price     int64           `json:"price,omitzero"`
	Edges     AuctionBidEdges `json:"edges,omitzero"`
}

type AuctionBidEdges struct {
	Player *Player `json:"player,omitzero"`
}

func AuctionBidAs(b *models.AuctionBid, role Role) *AuctionBid {
	if b == nil {
		return nil
	}
	return &AuctionBid{
		ID:        b.ID,
		AuctionID: b.AuctionID,
		Price:     b.Price,
		Edges:     AuctionBidEdges{Player: PlayerAs(b.Player, role)},
	}
}

type Auction struct {
	ID             uuid.UUID    `json:"id,omitzero"`
	CardID         uuid.UUID    `json:"card_id,omitzero"`
	TimeExtensions int          `json:"time_extensions,omitzero"`
	EndsAt         time.Time    `json:"ends_at,omitzero"`
	Edges          AuctionEdges `json:"edges,omitzero"`
}

type AuctionEdges struct {
	OwnedBy *Player       `json:"owned_by,omitzero"`
	Card    *Card         `json:"card,omitzero"`
	Bids    []*AuctionBid `json:"bids,omitzero"`
}

func AuctionAs(a *models.Auction, role Role) *Auction {
	if a == nil {
		return nil
	}
	var bids []*AuctionBid
	for i := range a.Bids {
		bids = append(bids, AuctionBidAs(&a.Bids[i], role))
	}
	return &Auction{
		ID:             a.ID,
		CardID:         a.CardID,
		TimeExtensions: a.TimeExtensions,
		EndsAt:         a.EndsAt,
		Edges: AuctionEdges{
			OwnedBy: PlayerAs(a.OwnedBy, role),
			Card:    CardAs(a.Card, role),
			Bids:    bids,
		},
	}
}

func AuctionsAs(as []*models.Auction, role Role) []*Auction {
	return list(as, func(a *models.Auction) *Auction { return AuctionAs(a, role) })
}

type Listing struct {
	ID         uuid.UUID    `json:"id,omitzero"`
	CreateTime time.Time    `json:"create_time,omitzero"`
	UpdateTime time.Time    `json:"update_time,omitzero"`
	CardID     uuid.UUID    `json:"card_id,omitzero"`
	Price      int64        `json:"price,omitzero"`
	Note       string       `json:"note,omitzero"`
	Edges      ListingEdges `json:"edges,omitzero"`
}

type ListingEdges struct {
	OwnedBy *Player `json:"owned_by,omitzero"`
	Card    *Card   `json:"card,omitzero"`
}

func ListingAs(l *models.Listing, role Role) *Listing {
	if l == nil {
		return nil
	}
	v := &Listing{
		ID:     l.ID,
		CardID: l.CardID,
		Price:  l.Price,
		Note:   l.Note,
		Edges: ListingEdges{
			OwnedBy: PlayerAs(l.OwnedBy, role),
			Card:    CardAs(l.Card, role),
		},
	}
	if role == Public {
		v.CreateTime = l.CreatedAt
		v.UpdateTime = l.UpdatedAt
	}
	return v
}

func ListingsAs(ls []*models.Listing, role Role) []*Listing {
	return list(ls, func(l *models.Listing) *Listing { return ListingAs(l, role) })
}

// list maps a slice. An empty one is sent as [], never null: the market
// pages read .length on these.
func list[M, V any](in []*M, f func(*M) *V) []*V {
	out := make([]*V, len(in))
	for i, m := range in {
		out[i] = f(m)
	}
	return out
}
