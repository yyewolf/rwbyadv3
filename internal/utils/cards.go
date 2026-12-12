package utils

import (
	"net/url"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

type Card struct{}

var Cards Card

func (card Card) IconURI(c *models.Card) string {
	uri, _ := url.JoinPath(Players.c.App.BaseURI, cards.MustGetImageURI(c.CardType, "icon", "webp"))
	return uri
}
