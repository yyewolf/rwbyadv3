package market

import (
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/commands/market/auctions"
	"github.com/yyewolf/rwbyadv3/internal/commands/market/listings"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		listings.ListingsCommand(deps),
		auctions.AuctionsCommand(deps),
	}
}
