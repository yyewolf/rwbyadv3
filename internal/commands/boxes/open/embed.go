package open

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// maxButtonsPerRow is Discord's limit: one action row holds at most five
// buttons.
const maxButtonsPerRow = 5

// generator builds one button per box type the player could open, showing
// how many they hold.
func (cmd *openCommand) generator(currentPlayer *models.Player) []discord.LayoutComponent {
	counts := currentPlayer.LootBoxesCount()

	var buttons []discord.InteractiveComponent
	for _, lootboxType := range models.LootBoxTypes() {
		buttons = append(buttons,
			discord.NewSecondaryButton(
				fmt.Sprintf("%d %s boxes", counts[lootboxType], lootboxType.Label()),
				fmt.Sprintf(componentIdFmt, currentPlayer.ID, lootboxType),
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
