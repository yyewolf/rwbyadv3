package open

import (
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func (cmd *openCommand) generator(currentPlayer *models.Player) discord.LayoutComponent {
	counts := currentPlayer.LootBoxesCount()

	var buttons []discord.InteractiveComponent
	for _, lootboxType := range models.LootBoxTypes() {
		buttons = append(buttons,
			discord.NewSecondaryButton(
				fmt.Sprintf("%d %s boxes", counts[lootboxType], lootboxType),
				fmt.Sprintf(componentIdFmt, currentPlayer.ID, lootboxType),
			),
		)
	}

	return discord.NewActionRow(
		buttons...,
	)
}
