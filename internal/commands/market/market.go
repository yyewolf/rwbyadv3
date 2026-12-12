package market

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/market/auctions"
	"github.com/yyewolf/rwbyadv3/internal/commands/market/listings"
	"github.com/yyewolf/rwbyadv3/internal/interfaces"
)

func Commands(app interfaces.App) []builder.Command {
	return []builder.Command{
		listings.ListingsCommand(app),
		auctions.AuctionsCommand(app),
	}
}
