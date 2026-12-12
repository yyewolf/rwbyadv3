package loots

import (
	"context"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

type DungeonLoot interface {
	GetID() string
	GetType() string
	GetX() int
	GetY() int

	Place(point [2]int) DungeonLoot

	Loot
}

type Loot interface {
	RewardText([]interface{}) string
	PickedUp(ctx context.Context, tx *models.DB, p *models.Player) error
}

var DungeonLoots = []DungeonLoot{
	Liens{},
}
