package duels

import (
	"reflect"
	"testing"

	"uuid"
)

func TestRewardsPayouts(t *testing.T) {
	full := Rewards{WinnerCardXP: 120, WinnerPlayerXP: 80, WinnerLiens: 250, LoserCardXP: 60, WinnerPercent: 100, LoserPercent: 50}
	got := full.payouts(SideOpponent)
	want := [2]Payout{
		{CardXP: 60, Notes: []string{"Paid at 50%: rewards shrink after a few fights a day."}},
		{Liens: 250, CardXP: 120, PlayerXP: 80},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("payouts = %+v, want %+v", got, want)
	}

	none := Rewards{WinnerCapped: true, LoserQuit: true}.payouts(SideChallenger)
	want = [2]Payout{{Notes: []string{CappedNote}}, {Notes: []string{QuitNote}}}
	if !reflect.DeepEqual(none, want) {
		t.Errorf("payouts = %+v, want %+v", none, want)
	}
}

func TestPayoutsOf(t *testing.T) {
	var p Payouts
	id := uuid.New()
	if got := p.Of(id, 0); !reflect.DeepEqual(got, Payout{}) {
		t.Errorf("unknown fight paid %+v", got)
	}
	p.Put(id, [2]Payout{{Liens: 5}, {CardXP: 7}})
	if p.Of(id, 0).Liens != 5 || p.Of(id, 1).CardXP != 7 {
		t.Error("the sides got mixed up")
	}
	if got := p.Of(id, -1); !reflect.DeepEqual(got, Payout{}) {
		t.Errorf("a spectator sees %+v", got)
	}
}
