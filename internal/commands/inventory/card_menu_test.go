package inventory

import (
	"strings"
	"testing"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// menuItems flattens a card menu into its items, in display order.
func menuItems(menu discord.OverflowMenuComponent) []discord.MenuActionItemComponent {
	var items []discord.MenuActionItemComponent
	for _, group := range menu.Groups {
		items = append(items, group.Components...)
	}
	return items
}

func TestCardMenuItems(t *testing.T) {
	card := &models.Card{ID: uuid.New(), Level: 3, Rarity: 2}
	id := card.ID.String()

	tests := []struct {
		name               string
		selected, favorite bool
		labels             []string
		disabled           []bool
		routes             []string
	}{
		{
			name:     "free card",
			labels:   []string{"Select", "Add to favorites", "Release"},
			disabled: []bool{false, false, false},
			routes:   []string{"select", "favorite", "release"},
		},
		{
			name:     "selected card",
			selected: true,
			labels:   []string{"Select", "Add to favorites", "Release"},
			disabled: []bool{true, false, true},
			routes:   []string{"select", "favorite", "release"},
		},
		{
			name:     "favorite card",
			favorite: true,
			labels:   []string{"Select", "Remove from favorites", "Release"},
			disabled: []bool{false, false, true},
			routes:   []string{"select", "unfavorite", "release"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			menu := CardMenu(card, tt.selected, tt.favorite)
			items := menuItems(menu)
			if len(items) != len(tt.labels) {
				t.Fatalf("items = %d, want %d", len(items), len(tt.labels))
			}
			for i, item := range items {
				if item.Label != tt.labels[i] {
					t.Errorf("item %d label = %q, want %q", i, item.Label, tt.labels[i])
				}
				if item.Disabled != tt.disabled[i] {
					t.Errorf("item %q disabled = %v, want %v", item.Label, item.Disabled, tt.disabled[i])
				}
				if want := "/card-menu/" + id + "/" + tt.routes[i]; item.CustomID != want {
					t.Errorf("item %q custom id = %q, want %q", item.Label, item.CustomID, want)
				}
				// Discord caps labels at 80 and descriptions at 100.
				if len(item.Label) > 80 || len(item.Description) > 100 {
					t.Errorf("item %q is over Discord's caps", item.Label)
				}
			}
		})
	}
}

func TestCardMenuReleaseIsDangerAndApart(t *testing.T) {
	card := &models.Card{ID: uuid.New(), Level: 10, Rarity: 4}
	menu := CardMenu(card, false, false)
	if len(menu.Groups) != 2 || len(menu.Groups[1].Components) != 1 {
		t.Fatalf("groups = %#v, want the release alone in a second group", menu.Groups)
	}
	release := menu.Groups[1].Components[0]
	if release.Style != discord.MenuActionItemStyleDanger {
		t.Errorf("release style = %v, want danger", release.Style)
	}
	if !strings.Contains(release.Description, "250Ⱡ") {
		t.Errorf("release description = %q, want the payout", release.Description)
	}
}
