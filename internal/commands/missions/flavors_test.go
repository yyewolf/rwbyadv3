package missions

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestFlavors pins the flavours of both kinds: the ids and titles are the
// v2 ones, every win text is filled and keeps the {earned} placeholder.
func TestFlavors(t *testing.T) {
	tests := []struct {
		kind   models.ExpeditionKind
		ids    []string
		titles map[string]string
	}{
		{
			kind: models.ExpeditionMission,
			ids:  []string{"search_rescue", "search_destroy", "perimeter_defense", "village_security", "bounty", "escort"},
			titles: map[string]string{
				"search_rescue":     "Search and Rescue",
				"search_destroy":    "Search and Destroy",
				"perimeter_defense": "Perimeter Defense",
				"village_security":  "Village Security",
				"bounty":            "Bounty",
				"escort":            "Escort",
			},
		},
		{
			kind: models.ExpeditionHunt,
			ids:  []string{"find_baby", "destroy_town", "kill_hero", "salem_task", "restore_sleep", "destroy_beacon"},
			titles: map[string]string{
				"find_baby":      "Find a Baby Grimm",
				"destroy_town":   "Destroy a Town",
				"kill_hero":      "Kill Hero",
				"salem_task":     "Salem Task",
				"restore_sleep":  "Restore and Sleep",
				"destroy_beacon": "Destroy Beacon",
			},
		},
	}

	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			flavors := Flavors(tt.kind)

			ids := make([]string, 0, len(flavors))
			for _, f := range flavors {
				ids = append(ids, f.ID)
				if f.Title != tt.titles[f.ID] {
					t.Errorf("flavour %s has title %q, want %q", f.ID, f.Title, tt.titles[f.ID])
				}
				if f.WinText == "" {
					t.Errorf("flavour %s has no win text", f.ID)
				}
				if !strings.Contains(f.WinText, "{earned}") {
					t.Errorf("flavour %s win text %q misses the {earned} placeholder", f.ID, f.WinText)
				}
			}
			if !slices.Equal(ids, tt.ids) {
				t.Errorf("Flavors(%s) ids = %v, want %v", tt.kind, ids, tt.ids)
			}
		})
	}
}

// TestFlavorByID rejects unknown and empty ids, and finds every known one.
func TestFlavorByID(t *testing.T) {
	for _, kind := range []models.ExpeditionKind{models.ExpeditionMission, models.ExpeditionHunt} {
		if _, ok := FlavorByID(kind, ""); ok {
			t.Errorf("FlavorByID(%s, \"\") = true, want false", kind)
		}
		if _, ok := FlavorByID(kind, "no_such_flavor"); ok {
			t.Errorf("FlavorByID(%s, \"no_such_flavor\") = true, want false", kind)
		}
		for _, f := range Flavors(kind) {
			got, ok := FlavorByID(kind, f.ID)
			if !ok || got != f {
				t.Errorf("FlavorByID(%s, %q) = %v, %v, want %v, true", kind, f.ID, got, ok, f)
			}
		}
	}
}

// TestPickFlavor always returns one of the kind's flavours.
func TestPickFlavor(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, kind := range []models.ExpeditionKind{models.ExpeditionMission, models.ExpeditionHunt} {
		want := Flavors(kind)
		for range 200 {
			got := PickFlavor(kind, rng)
			if !slices.Contains(want, got) {
				t.Fatalf("PickFlavor(%s) = %+v, not one of %+v", kind, got, want)
			}
		}
	}
}

// TestRewardStory pins the return DM text: a known flavour uses its win
// text with {earned} filled, a failed hunt and an unknown flavour fall
// back to today's lines.
func TestRewardStory(t *testing.T) {
	tests := []struct {
		name    string
		kind    models.ExpeditionKind
		flavor  string
		rewards Rewards

		want []string
	}{
		{
			name:    "known flavour uses its win text",
			kind:    models.ExpeditionMission,
			flavor:  "search_destroy",
			rewards: Rewards{CardXP: 100, Liens: 270},
			want: []string{
				"You successfully cleared out the Grimms !\nYou earned : **100** XP and **270** Ⱡ",
			},
		},
		{
			name:    "known flavour with boxes keeps the extra lines",
			kind:    models.ExpeditionHunt,
			flavor:  "destroy_beacon",
			rewards: Rewards{CardXP: 300, Liens: 627, ClassicBoxes: 1, RareBoxes: 1, BoxesDropped: true},
			want: []string{
				"You successfully destroyed **Beacon** !\nYou earned : **300** XP and **627** Ⱡ",
				"1 Classic Box(es)",
				"1 Rare Box(es)",
				"Some boxes did not fit in your backpack.",
			},
		},
		{
			name:    "failed hunt falls back to today's line",
			kind:    models.ExpeditionHunt,
			flavor:  "kill_hero",
			rewards: Rewards{CardXP: 150, Failed: true},
			want: []string{
				"The hunt failed : your card comes back with **150** XP and nothing else.",
			},
		},
		{
			name:    "unknown flavour falls back to today's lines",
			kind:    models.ExpeditionMission,
			flavor:  "",
			rewards: Rewards{CardXP: 100, Liens: 270, ClassicBoxes: 1},
			want: []string{
				"You earned : **100** XP and **270** Ⱡ.",
				"1 Classic Box(es)",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RewardStory(tt.kind, tt.flavor, tt.rewards)
			if !slices.Equal(got, tt.want) {
				t.Errorf("RewardStory(%s, %q, %+v) = %q, want %q", tt.kind, tt.flavor, tt.rewards, got, tt.want)
			}
		})
	}
}
