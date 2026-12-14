package open

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/lootbox"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// maxButtonsPerRow is Discord's limit: one action row holds at most five
// buttons.
const maxButtonsPerRow = 5

// generator builds one button per shelf row the player could open: the
// three tiers, then one per set the player holds, then the card boxes.
// The tiers stay listed even at zero so the shelf keeps its shape; the
// other rows only show up when held.
func (cmd *openCommand) generator(currentPlayer *models.Player) []discord.LayoutComponent {
	counts := make(map[lootbox.Kind]int)
	for _, box := range currentPlayer.Lootboxes {
		counts[lootbox.KindOf(&box)]++
	}

	var buttons []discord.InteractiveComponent
	for _, kind := range shelfKinds(counts) {
		buttons = append(buttons,
			discord.NewSecondaryButton(
				fmt.Sprintf("%d %s boxes", counts[kind], shelfLabel(kind)),
				fmt.Sprintf(componentIdFmt, currentPlayer.ID, url.PathEscape(string(kind))),
			),
		)
	}

	var rows []discord.LayoutComponent
	for len(buttons) > 0 {
		row := buttons
		if len(row) > maxButtonsPerRow {
			row = row[:maxButtonsPerRow]
		}
		rows = append(rows, discord.NewActionRow(row...))
		buttons = buttons[len(row):]
	}

	return rows
}

// shelfKinds lists the rows of a player's shelf, in display order: the
// tiers, the held sets by name, then the card boxes.
func shelfKinds(counts map[lootbox.Kind]int) []lootbox.Kind {
	kinds := make([]lootbox.Kind, 0, len(counts))
	for _, t := range models.LootBoxTypes() {
		kinds = append(kinds, lootbox.Kind(t))
	}

	var sets []lootbox.Kind
	for k := range counts {
		if strings.HasPrefix(string(k), "set:") {
			sets = append(sets, k)
		}
	}
	sort.Slice(sets, func(i, j int) bool { return sets[i] < sets[j] })
	kinds = append(kinds, sets...)

	if counts[lootbox.KindCard] > 0 {
		kinds = append(kinds, lootbox.KindCard)
	}

	return kinds
}

// shelfLabel is the user-facing name of a shelf row: the tier, the set,
// or "card".
func shelfLabel(k lootbox.Kind) string {
	if set, ok := strings.CutPrefix(string(k), "set:"); ok {
		return set
	}
	return string(k)
}
