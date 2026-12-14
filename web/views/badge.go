package views

import "github.com/yyewolf/rwbyadv3/internal/badges"

// BadgeView is a badge as the Activity shows one newly earned: the line
// the box and trade summary screens print after the cards.
type BadgeView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
}

// BadgeAs shapes one registry badge for the web.
func BadgeAs(b badges.Badge) BadgeView {
	return BadgeView{ID: b.ID, Name: b.Name, Emoji: b.Emoji}
}

// BadgesAs shapes a list of registry badges in order, as an empty list
// rather than nil when there is none.
func BadgesAs(bs []badges.Badge) []BadgeView {
	out := make([]BadgeView, 0, len(bs))
	for _, b := range bs {
		out = append(out, BadgeAs(b))
	}
	return out
}
