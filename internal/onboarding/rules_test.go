package onboarding

import (
	"fmt"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins what a new player starts with.
func TestRulebook(t *testing.T) {
	st := newStarter("p", "name")
	b := rulebook.New()
	b.Section("A new player")
	b.Rule("liens", st.player.Liens)
	b.Rule("level", st.player.Level)
	b.Rule("XP to level 2", st.player.ExperiencePointsThreshold)
	b.Rule("box slots", st.player.BackpackLevel)
	b.Rule("dungeons left", st.limits.DungeonsLeft)
	b.Rule("daily streak", st.daily.Streak)
	b.Rule("has starred", st.star.HasStarred)
	for _, box := range st.boxes {
		b.Rule("box", fmt.Sprint(box.Type, " for ", box.CardTypeID))
	}
	rulebook.Check(t, "rules", b)
}
