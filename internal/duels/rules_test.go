package duels

import (
	"fmt"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the player duels: timeouts, the daily reward cap, the
// rewards' formulas and how missed turns end a duel.
func TestRulebook(t *testing.T) {
	b := rulebook.New()
	b.Section("Constants")
	b.Consts(t, ".")

	b.Section("Winner liens by winner level")
	for _, lvl := range []int64{1, 10, 50, 100} {
		b.Rule(fmt.Sprint("level ", lvl), liensBase+liensPerWinnerLevel*lvl)
	}

	b.Section("Missed turns: missed before (challenger, opponent), who picked -> outcome")
	for _, c := range []struct {
		missed [2]int
		picked [2]bool
	}{
		{[2]int{0, 0}, [2]bool{true, false}}, {[2]int{0, 1}, [2]bool{true, false}},
		{[2]int{1, 1}, [2]bool{false, false}}, {[2]int{1, 0}, [2]bool{false, false}},
		{[2]int{0, 0}, [2]bool{false, false}},
	} {
		s := State{Status: models.DuelActive, Winner: -1, Missed: c.missed}
		for side, picked := range c.picked {
			if picked {
				s, _ = s.RecordChoice(Side(side), "a")
			}
		}
		s = s.TimeoutTurn([2]string{"f", "f"})
		if !s.Finished {
			s = s.ResolveTurn() // the engine plays the locked pair
		}
		b.Linef("%v %v -> finished=%v winner=%d reason=%s missed=%v turn=%d", c.missed, c.picked, s.Finished, s.Winner, s.EndReason, s.Missed, s.Turn())
	}
	s := State{Status: models.DuelActive, Winner: -1, Missed: [2]int{1, 0}}
	s, _ = s.RecordChoice(SideChallenger, "a")
	b.Rule("a move in time clears its side's missed count", s.Missed)
	b.Rule("forfeit by the challenger", fmt.Sprint(State{}.Forfeit(SideChallenger).Winner, " ", State{}.Forfeit(SideChallenger).EndReason))

	b.Section("Reward share by fights already rewarded today (%)")
	for n := 0; n <= MaxRewardsPerDay; n++ {
		b.Rule(fmt.Sprint("after ", n), RewardPercent(n, MaxRewardsPerDay))
	}

	var total int64
	for n := 0; n < MaxRewardsPerDay; n++ {
		total += RewardPercent(n, MaxRewardsPerDay)
	}
	b.Section("A day of rewarded fights")
	b.Rule("a day's rewarded fights add up to (% of one full fight)", total)
	b.Rule("duel and grimm counters", "separate per player: DuelsRewardedToday, GrimmRewardedToday")
	b.Rule("a bought XP boost", "lifts the winner's card and player XP rolls")
	b.Rule("loser card XP", "the winner card's roll / 2, rolled with the loser's boost, capped at the loser card's own win roll")
	b.Linef("loserCardXP(winner roll, own win roll): (120, 100)=%d, (120, 40)=%d, (0, 40)=%d, (120, 0)=%d",
		loserCardXP(120, 100), loserCardXP(120, 40), loserCardXP(0, 40), loserCardXP(120, 0))
	b.Rule("a forfeit or two missed turns", fmt.Sprintf("pay nobody before %d resolved turns, then the winner only", minTurnsForQuitRewards))
	b.Linef("scale rounds down: scale(101, 50)=%d, scale(3, 50)=%d, scale(51, 25)=%d",
		scale(101, 50), scale(3, 50), scale(51, 25))

	b.Section("Reward lines")
	for _, r := range []Rewards{
		{WinnerCardXP: 100, LoserCardXP: 50, WinnerPlayerXP: 30, WinnerLiens: 60},
		{WinnerCapped: true, LoserCardXP: 50},
		{WinnerCapped: true, LoserCapped: true},
		{WinnerCardXP: 50, LoserCardXP: 12, WinnerPlayerXP: 15, WinnerLiens: 30, WinnerPercent: 50, LoserPercent: 25},
		{WinnerCardXP: 100, WinnerPlayerXP: 30, WinnerLiens: 60, LoserQuit: true},
	} {
		b.Rule(fmt.Sprintf("%+v", r), r.Lines())
	}
	rulebook.Check(t, "rules", b)
}
