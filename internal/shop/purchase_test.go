package shop

import (
	"errors"
	"testing"
)

func TestRefusals(t *testing.T) {
	for _, err := range []error{errNotEnoughLiens, errNotEnoughDust, errBackpackFull, errNotEnoughBoxes} {
		if _, ok := Refusal(err); !ok {
			t.Errorf("%v is not explained to the player", err)
		}
	}
	if _, ok := Refusal(errors.New("db down")); ok {
		t.Error("an unexpected error is explained as a Refusal")
	}
}
