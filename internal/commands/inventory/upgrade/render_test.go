package upgrade

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/upgrade"
)

// withRenderCard gives Primitive() a definition to read names from.
func withRenderCard(t *testing.T) {
	t.Helper()
	cards.Cards = map[string]*cards.Card{
		"ruby": {ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter},
	}
	t.Cleanup(func() { cards.Cards = nil })
}

// renderCard builds a ruby card with the given Value and centi-EV.
func renderCard(iv float64, ev int) *models.Card {
	return &models.Card{CardType: "ruby", IndividualValue: iv, EffortValue: ev}
}

// buttonsIn collects a layout's buttons by custom id.
func buttonsIn(components []discord.LayoutComponent) map[string]discord.ButtonComponent {
	got := map[string]discord.ButtonComponent{}
	for _, row := range components {
		actionRow, ok := row.(discord.ActionRowComponent)
		if !ok {
			continue
		}
		for _, component := range actionRow.Components {
			if button, ok := component.(discord.ButtonComponent); ok {
				got[button.CustomID] = button
			}
		}
	}
	return got
}

// buttonsOf collects an update's buttons by custom id.
func buttonsOf(t *testing.T, m discord.MessageUpdate) map[string]discord.ButtonComponent {
	t.Helper()

	if m.Components == nil {
		return map[string]discord.ButtonComponent{}
	}
	return buttonsIn(*m.Components)
}

// TestStartViewShowsFeeAndOdds: the entry screen names the card, its EV, the
// fee it will take and the first push's odds.
func TestStartViewShowsFeeAndOdds(t *testing.T) {
	withRenderCard(t)
	card := renderCard(71.23, 600)

	view := StartView(card)
	content := view.Content

	if want := "EV 6.00/15"; !strings.Contains(content, want) {
		t.Errorf("start view = %q, want it to contain %q", content, want)
	}
	if want := fmt.Sprintf("Entry fee: **%d**Ⱡ", upgrade.Fee(600)); !strings.Contains(content, want) {
		t.Errorf("start view = %q, want it to contain %q", content, want)
	}
	pct := int(math.Round(upgrade.HitChance(600, 0) * 100))
	if want := fmt.Sprintf("First push: %d%%", pct); !strings.Contains(content, want) {
		t.Errorf("start view = %q, want it to contain %q", content, want)
	}
	if _, ok := buttonsIn(view.Components)[fmt.Sprintf("/upgrade-card/%s/confirm/%d", card.ID, card.EffortValue)]; !ok {
		t.Errorf("start view buttons = %v, want the Start button", buttonsIn(view.Components))
	}
	startLabel := fmt.Sprintf("Start (%d Ⱡ)", upgrade.Fee(600))
	for _, button := range buttonsIn(view.Components) {
		if button.Label == startLabel {
			return
		}
	}
	t.Errorf("start view buttons have no %q label", startLabel)
}

// TestStartViewMaxedHasNoComponents: a card at the cap cannot be upgraded, so
// it gets no button at all.
func TestStartViewMaxedHasNoComponents(t *testing.T) {
	withRenderCard(t)

	view := StartView(renderCard(71.23, upgrade.EVCap))

	if len(view.Components) > 0 {
		t.Errorf("maxed card start view has components: %v", view.Components)
	}
	if content := view.Content; !strings.Contains(content, "This card's EV is maxed.") {
		t.Errorf("start view = %q, want the maxed line", content)
	}
}

// TestSessionViewBankFollowsThePile: Bank is only pressable once the player
// has something to bank.
func TestSessionViewBankFollowsThePile(t *testing.T) {
	withRenderCard(t)

	session := &models.CardUpgradeSession{StartEV: 0, Unbanked: 0, Pushes: 0, Fee: upgrade.Fee(0)}

	buttons := buttonsOf(t, SessionView(renderCard(50, 0), session))
	if len(buttons) != 2 {
		t.Fatalf("session view buttons = %v, want Push and Bank", buttons)
	}
	var bank discord.ButtonComponent
	for _, button := range buttons {
		if button.Label == "Bank" {
			bank = button
		}
	}
	if !bank.Disabled {
		t.Error("Bank button is enabled while the unbanked pile is empty")
	}

	session.Unbanked = 50
	buttons = buttonsOf(t, SessionView(renderCard(50, 0), session))
	for _, button := range buttons {
		if button.Label == "Bank" && button.Disabled {
			t.Error("Bank button is disabled while there is EV to bank")
		}
	}
}

// TestEndViewWithoutCardSaysSo: a card that changed owner banks nothing.
func TestEndViewWithoutCardSaysSo(t *testing.T) {
	withRenderCard(t)

	out := &upgrade.Outcome{Session: &models.CardUpgradeSession{StartEV: 400, Unbanked: 200}, Banked: 0}

	view := EndView(nil, out)
	if content := *view.Content; !strings.Contains(content, "This card is no longer yours, nothing was banked.") {
		t.Errorf("end view = %q, want the no-longer-yours line", content)
	}
}

// TestEndViewMissNamesTheLostPile: a miss says how much unbanked EV went
// away and where the card stays.
func TestEndViewMissNamesTheLostPile(t *testing.T) {
	withRenderCard(t)

	out := &upgrade.Outcome{
		Session: &models.CardUpgradeSession{StartEV: 400},
		Step:    upgrade.StepMiss,
		Lost:    200,
	}

	content := *EndView(renderCard(71.23, 400), out).Content
	if want := "You lost 2.00 unbanked EV"; !strings.Contains(content, want) {
		t.Errorf("miss view = %q, want it to contain %q", content, want)
	}
	if want := "stays at EV 4.00"; !strings.Contains(content, want) {
		t.Errorf("miss view = %q, want it to contain %q", content, want)
	}
}
