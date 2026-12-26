package lootbox

import (
	"context"
	"testing"
)

// TestOpenRefusesNoRand: an open without a source is refused before it
// touches the database.
func TestOpenRefusesNoRand(t *testing.T) {
	if _, err := Open(context.Background(), nil, OpenRequest{PlayerID: "p"}); err != errNoRand {
		t.Fatalf("Open without Rand = %v, want errNoRand", err)
	}
}
