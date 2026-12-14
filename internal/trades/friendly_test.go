package trades

import "testing"

func TestFriendlyTooManyCards(t *testing.T) {
	if got := FriendlyError(ErrTooManyCards); got != "An offer can hold at most 25 cards per side." {
		t.Fatalf("got %q", got)
	}
}
