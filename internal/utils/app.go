package utils

import (
	"github.com/google/uuid"
	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/events"
)

type app struct{}

var App app

func (app) DispatchNewListing(deps *deps.Deps, id uuid.UUID) {
	deps.Events.Send(events.NewListing, id)
}

func (app) DispatchRemoveListing(deps *deps.Deps, id uuid.UUID) {
	deps.Events.Send(events.RemoveListing, id)
}

func (app) DispatchNewAuction(deps *deps.Deps, id uuid.UUID) {
	deps.Events.Send(events.NewAuction, id)
}

func (app) DispatchUpdateAuction(deps *deps.Deps, id uuid.UUID) {
	deps.Events.Send(events.UpdateAuction, id)
}

func (app) DispatchRemoveAuction(deps *deps.Deps, id uuid.UUID) {
	deps.Events.Send(events.RemoveAuction, id)
}

func (app) DispatchNewBid(deps *deps.Deps, id uuid.UUID) {
	deps.Events.Send(events.BidAuction, id)
}
