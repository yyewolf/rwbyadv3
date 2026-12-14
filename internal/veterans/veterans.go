// Package veterans hands v1 players their welcome-back pack: the pack's
// constants, the one-time claim run at /begin and from the periodic job,
// and the CLI import that fills the veterans table. The pack is granted
// exactly once per Discord id — the row's claim stamp and the transaction's
// row lock keep a second claim out.
package veterans

import (
	"fmt"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/utils"
)

const (
	// PackClassic is how many classic boxes the pack holds.
	PackClassic = 10

	// PackRare is how many rare boxes the pack holds.
	PackRare = 5

	// PackLiens is how many Ⱡ the pack adds to the player's wallet.
	PackLiens int64 = 10_000

	// ClaimWindow is how long after the import a veteran can still claim
	// the pack: an older unclaimed row is treated as absent, and the
	// periodic job purges it.
	ClaimWindow = 365 * 24 * time.Hour
)

// MainSets are the sets the pack's special box rolls from. The import picks
// one per veteran — their top card's team, or one of the three at random —
// and a claim grants a box of exactly that set.
var MainSets = []string{"Team RWBY", "Team JNPR", "Team STRQ"}

// Claimed is what a successful claim reports to the caller: the set box's
// team and, when the import matched the veteran's top card to a main-team
// character, its name — empty when the set was picked at random.
type Claimed struct {
	SetID    string
	CardName string
}

// WelcomeBack is the text a successful claim shows: the greeting, the pack
// list and the set box's team. /begin adds it to its reply and the periodic
// job puts it in the DM it queues, so the wording lives in one place.
func WelcomeBack(c *Claimed) string {
	var box string
	if c.CardName != "" {
		box = fmt.Sprintf("Your %s's been waiting for you: here's a %s box.", c.CardName, c.SetID)
	} else {
		box = fmt.Sprintf("Here's a %s box.", c.SetID)
	}

	return utils.Joinln(
		"Welcome back, hunter. You played RWBY Adventures before: here's a 🎖️ Veteran badge and a pack to start again.",
		"Your pack :",
		fmt.Sprintf("- 1 special set box, %d rare boxes, %d classic boxes and %dⱠ.", PackRare, PackClassic, PackLiens),
		box,
	)
}
