package filters

import (
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

func TestIsType(t *testing.T) {
	grimm := &cards.Card{ID: "beowolf", Type: cards.CardTypeGrimm}
	character := &cards.Card{ID: "ruby", Type: cards.CardTypeCharacter}
	// A card written before the type field parses with an empty type.
	untyped := &cards.Card{ID: "legacy"}

	if !IsType(cards.CardTypeGrimm)(grimm) {
		t.Error("IsType(grimm) must match a grimm card")
	}
	if IsType(cards.CardTypeGrimm)(character) {
		t.Error("IsType(grimm) must not match a character card")
	}
	if !IsType(cards.CardTypeCharacter)(character) {
		t.Error("IsType(character) must match a character card")
	}
	if IsType(cards.CardTypeCharacter)(grimm) {
		t.Error("IsType(character) must not match a grimm card")
	}
	if !IsType(cards.CardTypeCharacter)(untyped) {
		t.Error("IsType(character) must match a card without a type")
	}
	if IsType(cards.CardTypeGrimm)(untyped) {
		t.Error("IsType(grimm) must not match a card without a type")
	}
}

func TestIsTypeThroughFilter(t *testing.T) {
	cs := []*cards.Card{
		{ID: "beowolf", Type: cards.CardTypeGrimm},
		{ID: "ruby", Type: cards.CardTypeCharacter},
	}

	kept := NewFilter(IsType(cards.CardTypeCharacter))(cs)
	if len(kept) != 1 || kept[0].ID != "ruby" {
		t.Errorf("expected only ruby, got %v", kept)
	}

	kept = NewFilter(IsType(cards.CardTypeGrimm))(cs)
	if len(kept) != 1 || kept[0].ID != "beowolf" {
		t.Errorf("expected only beowolf, got %v", kept)
	}
}
