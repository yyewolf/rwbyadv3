package utils

import (
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

type Player struct {
	c *env.Config
}

func init() {
	Players = Player{
		c: env.Get(),
	}
}

var Players Player

func (p Player) MaxSlots(player *models.Player) int64 {
	return player.BackpackLevel * int64(p.c.App.BackpackSize)
}

func (p Player) UsedSlots(player *models.Player) int64 {
	return int64(len(player.Cards)) + player.BackpackReservedSlots
}

func (p Player) AvailableSlots(player *models.Player) int64 {
	return p.MaxSlots(player) - p.UsedSlots(player)
}
