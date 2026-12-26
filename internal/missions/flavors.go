package missions

import (
	"strings"

	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Flavor is a v2 mission or hunt flavour: a title shown when the card
// leaves, and a win text told when it comes back. WinText carries the
// {earned} placeholder, filled with the expedition's reward summary.
type Flavor struct {
	ID      string
	Title   string
	WinText string
}

// The v2 flavours, in v2's order. The random names of the original win
// texts (the rescued, the defended city, the killed hero) are dropped: a
// flavour is one static string.
var (
	missionFlavors = []Flavor{
		{
			ID:      "search_rescue",
			Title:   "Search and Rescue",
			WinText: "You successfully rescued someone !\nYou earned : {earned}",
		},
		{
			ID:      "search_destroy",
			Title:   "Search and Destroy",
			WinText: "You successfully cleared out the Grimms !\nYou earned : {earned}",
		},
		{
			ID:      "perimeter_defense",
			Title:   "Perimeter Defense",
			WinText: "You successfully defended the kingdom !\nYou earned : {earned}",
		},
		{
			ID:      "village_security",
			Title:   "Village Security",
			WinText: "You successfully defended a village !\nYou earned : {earned}",
		},
		{
			ID:      "bounty",
			Title:   "Bounty",
			WinText: "You successfully captured a bounty !\nYou earned : {earned}",
		},
		{
			ID:      "escort",
			Title:   "Escort",
			WinText: "You successfully escorted someone !\nYou earned : {earned}",
		},
	}
	huntFlavors = []Flavor{
		{
			ID:      "find_baby",
			Title:   "Find a Baby Grimm",
			WinText: "You successfully found a Baby Grimm !\nYou earned : {earned}",
		},
		{
			ID:      "destroy_town",
			Title:   "Destroy a Town",
			WinText: "You successfully destroyed a town !\nYou earned : {earned}",
		},
		{
			ID:      "kill_hero",
			Title:   "Kill Hero",
			WinText: "You successfully killed a hero !\nYou earned : {earned}",
		},
		{
			ID:      "salem_task",
			Title:   "Salem Task",
			WinText: "You successfully achieved what Salem told you to do !\nYou earned : {earned}",
		},
		{
			ID:      "restore_sleep",
			Title:   "Restore and Sleep",
			WinText: "You successfully **took a rest** !\nYou earned : {earned}",
		},
		{
			ID:      "destroy_beacon",
			Title:   "Destroy Beacon",
			WinText: "You successfully destroyed **Beacon** !\nYou earned : {earned}",
		},
	}
)

// Flavors lists the flavours of one kind of expedition.
func Flavors(kind models.ExpeditionKind) []Flavor {
	switch kind {
	case models.ExpeditionMission:
		return missionFlavors
	case models.ExpeditionHunt:
		return huntFlavors
	default:
		return nil
	}
}

// FlavorByID finds one flavour of the kind by its id; an unknown or empty
// id is false, so rows from before the flavours fall back to today's text.
func FlavorByID(kind models.ExpeditionKind, id string) (Flavor, bool) {
	for _, f := range Flavors(kind) {
		if f.ID == id {
			return f, true
		}
	}
	return Flavor{}, false
}

// PickFlavor rolls a flavour of the kind from r, each equally likely.
func PickFlavor(r lootkit.Source, kind models.ExpeditionKind) Flavor {
	fs := Flavors(kind)
	if len(fs) == 0 {
		return Flavor{}
	}
	return fs[lootkit.Uniform(0, len(fs)-1).Int(r)]
}

// RewardStory renders the reward part of the return DM. A failed hunt
// never gets a win text, whatever the flavour.
func RewardStory(kind models.ExpeditionKind, flavor string, rewards Rewards) []string {
	f, ok := FlavorByID(kind, flavor)
	if ok && !rewards.Failed {
		earned := earnedSummary(rewards)
		return append([]string{strings.ReplaceAll(f.WinText, "{earned}", earned)}, extraLines(rewards)...)
	}
	return rewardLines(rewards)
}

// earnedSummary is what the flavour's {earned} placeholder is filled with:
// the payload of today's earned line, without its "You earned : " prefix
// (the flavour already says it) and trailing period.
func earnedSummary(rewards Rewards) string {
	s := strings.TrimPrefix(earnedLine(rewards), "You earned : ")
	return strings.TrimSuffix(s, ".")
}
