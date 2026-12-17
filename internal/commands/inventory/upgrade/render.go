package upgrade

// The minigame's message views: the entry screen, an open session and the
// end of a session. They are pure renders over what the engine produced.

import (
	"fmt"
	"math"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/upgrade"
	"github.com/yyewolf/rwbyadv3/internal/utils"
)

// pushPercent renders a hit chance as a whole percentage.
func pushPercent(chance float64) int {
	return int(math.Round(chance * 100))
}

// StartView renders the minigame's entry screen for a card: the EV it would
// train, the fee the session takes and the first push's odds. A card at the
// cap has nothing left to train, so it shows why instead of a button.
func StartView(c *models.Card) discord.MessageCreate {
	header := fmt.Sprintf("⚒ %s · Value %.2f%% · EV %d/15", c.Primitive().Name, c.IndividualValue, c.EffortValue)

	if c.EffortValue >= upgrade.EVCap {
		return discord.NewMessageCreate().
			WithContent(utils.Joinln(header, "This card's EV is maxed."))
	}

	fee := upgrade.Fee(c.EffortValue)
	return discord.NewMessageCreate().
		WithContent(utils.Joinln(
			header,
			fmt.Sprintf("Entry fee: **%d**Ⱡ · First push: %d%%", fee, pushPercent(upgrade.HitChance(c.EffortValue, 0))),
		)).
		AddActionRow(discord.NewPrimaryButton(fmt.Sprintf("Start (%d Ⱡ)", fee), fmt.Sprintf(upgradeCardConfirmFormat, c.ID, c.EffortValue)))
}

// SessionView renders an open session: the unbanked pile riding on the card,
// what the entry cost and the next push's odds.
func SessionView(c *models.Card, s *models.CardUpgradeSession) discord.MessageUpdate {
	return discord.NewMessageUpdate().
		WithContent(utils.Joinln(
			fmt.Sprintf("⚒ %s · Value %.2f%% · EV %d (+%d unbanked)", c.Primitive().Name, c.IndividualValue, s.StartEV, s.Unbanked),
			fmt.Sprintf("Entry paid: %d Ⱡ · Next push: %d%%", s.Fee, pushPercent(upgrade.HitChance(s.StartEV+s.Unbanked, s.Pushes))),
		)).
		AddActionRow(
			discord.NewPrimaryButton("Push", fmt.Sprintf(upgradeSessionPushFormat, s.ID)),
			bankButton(s),
		)
}

// bankButton is the session's Bank button, disabled while the unbanked pile
// is empty.
func bankButton(s *models.CardUpgradeSession) discord.InteractiveComponent {
	button := discord.NewSecondaryButton("Bank", fmt.Sprintf(upgradeSessionBankFormat, s.ID))
	if s.Unbanked == 0 {
		return button.AsDisabled()
	}
	return button
}

// EndView renders a finished session and clears its buttons, so the stale
// ones cannot be pressed again. A card that is no longer the session
// player's banks nothing.
func EndView(c *models.Card, o *upgrade.Outcome) discord.MessageUpdate {
	if c == nil {
		return discord.NewMessageUpdate().
			WithContent("This card is no longer yours, nothing was banked.").
			WithComponents()
	}

	var content string
	switch {
	case o.Expired:
		content = fmt.Sprintf("This session went idle and banked +%d EV.", o.Banked)
	case o.Step == upgrade.StepMiss && o.Lost == 0:
		content = fmt.Sprintf("Missed! The entry fee is gone. %s stays at EV %d.",
			c.Primitive().Name, o.Session.StartEV)
	case o.Step == upgrade.StepMiss:
		content = fmt.Sprintf("Missed! You lost %d unbanked EV. %s stays at EV %d.",
			o.Lost, c.Primitive().Name, o.Session.StartEV)
	default:
		content = fmt.Sprintf("Banked +%d EV. %s is now EV %d/15.", o.Banked, c.Primitive().Name, c.EffortValue)
	}

	return discord.NewMessageUpdate().WithContent(content).WithComponents()
}
