package utils

import (
	"github.com/google/uuid"
	"github.com/yyewolf/rwbyadv3/internal/events"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

type app struct{}

var App app

func (app) DispatchNewListing(app interfaces.App, id uuid.UUID) {
	app.Events().Send(events.NewListing, id)
}

func (app) DispatchRemoveListing(app interfaces.App, id uuid.UUID) {
	app.Events().Send(events.RemoveListing, id)
}

func (app) DispatchNewAuction(app interfaces.App, id uuid.UUID) {
	app.Events().Send(events.NewAuction, id)
}

func (app) DispatchUpdateAuction(app interfaces.App, id uuid.UUID) {
	app.Events().Send(events.UpdateAuction, id)
}

func (app) DispatchRemoveAuction(app interfaces.App, id uuid.UUID) {
	app.Events().Send(events.RemoveAuction, id)
}

func (app) DispatchNewBid(app interfaces.App, id uuid.UUID) {
	app.Events().Send(events.BidAuction, id)
}
