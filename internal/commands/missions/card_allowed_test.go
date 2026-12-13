package missions

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestCardAllowed pins which cards each expedition kind sends away: hunts
// take a Grimm, missions a character. Cards written before the type field
// existed, and cards the library does not know, count as characters.
func TestCardAllowed(t *testing.T) {
	character := &cards.Card{ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter}
	grimm := &cards.Card{ID: "beowolf", Name: "Beowolf", Type: cards.CardTypeGrimm}
	legacy := &cards.Card{ID: "zwei", Name: "Zwei"}

	tests := []struct {
		name string
		kind models.ExpeditionKind
		def  *cards.Card
		want bool
	}{
		{name: "mission takes a character", kind: models.ExpeditionMission, def: character, want: true},
		{name: "mission refuses a grimm", kind: models.ExpeditionMission, def: grimm, want: false},
		{name: "hunt takes a grimm", kind: models.ExpeditionHunt, def: grimm, want: true},
		{name: "hunt refuses a character", kind: models.ExpeditionHunt, def: character, want: false},
		{name: "untyped card counts as a character", kind: models.ExpeditionMission, def: legacy, want: true},
		{name: "untyped card cannot hunt", kind: models.ExpeditionHunt, def: legacy, want: false},
		{name: "unknown card counts as a character", kind: models.ExpeditionMission, def: nil, want: true},
		{name: "unknown card cannot hunt", kind: models.ExpeditionHunt, def: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cardAllowed(tt.kind, tt.def); got != tt.want {
				t.Errorf("cardAllowed(%s, %+v) = %v, want %v", tt.kind, tt.def, got, tt.want)
			}
		})
	}
}
