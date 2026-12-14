package pve

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// prettyName turns an attack id into readable text: petal_dash → Petal Dash.
func prettyName(id string) string {
	if id == "semblance" {
		return "Semblance"
	}
	words := strings.Split(strings.ReplaceAll(id, "-", "_"), "_")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// fighterName is a fighter snapshot's display name.
func fighterName(s models.DuelFighter) string {
	if def := cards.Cards[s.CardType]; def != nil {
		return def.Name
	}
	return s.CardType
}

// fighterNames is both fighters' display names, the player first.
func fighterNames(f *models.PveFight) [2]string {
	var out [2]string
	for i, s := range f.Fighters.V {
		if i < 2 {
			out[i] = fighterName(s)
		}
	}
	return out
}

// choiceLabel is a choice button's label: the attack's name, or the
// semblance with its Aura cost.
func choiceLabel(def *cards.Card, c duel.Choice) string {
	if c.Semblance {
		if sb := def.Semblance; sb != nil && sb.AuraCost > 0 {
			return fmt.Sprintf("Semblance (%d aura)", sb.AuraCost)
		}
		return "Semblance"
	}
	for _, atk := range def.Attacks {
		if atk.ID == c.Attack {
			return atk.Name
		}
	}
	return prettyName(c.Attack)
}

// maxEventLines bounds how much of the last turn the embed shows.
const maxEventLines = 12

// lastLines keeps the end of a rendered turn, so long turns fit the embed.
func lastLines(lines []string, max int) []string {
	if len(lines) <= max {
		return lines
	}
	return lines[len(lines)-max:]
}

// FightEmbed renders an active fight: both fighters, the bars, the turn and
// the last turn's events. The events render with duels.Render, the same
// lines a duel shows.
func FightEmbed(f *models.PveFight, fight *duel.Fight, events []duel.Event, notes []string) discord.Embed {
	names := fighterNames(f)
	turn := len(f.Choices.V) + 1

	title := fmt.Sprintf("⚔️ %s vs %s", names[0], names[1])
	var desc strings.Builder
	for _, line := range lastLines(duels.Render(events, names), maxEventLines) {
		desc.WriteString(line + "\n")
	}
	for _, note := range notes {
		desc.WriteString("> " + note + "\n")
	}

	embed := discord.NewEmbed().
		WithTitle(title).
		WithColor(0x2b2d31).
		WithDescriptionf("Turn %d\n\n%s", turn, desc.String())

	return embed.AddFields(duels.FighterFields(f.Fighters.V, names, fight)...)
}

// OutcomeEmbed renders a finished fight.
func OutcomeEmbed(f *models.PveFight, events []duel.Event, notes []string) discord.Embed {
	names := fighterNames(f)
	var title string
	if f.Result == nil {
		title = "⚔️ Fight — over"
	} else {
		title = "⚔️ Fight — " + resultTitle(*f.Result)
	}

	var lines strings.Builder
	for _, line := range lastLines(duels.Render(events, names), maxEventLines) {
		lines.WriteString(line + "\n")
	}
	for _, note := range notes {
		lines.WriteString("> " + note + "\n")
	}

	return discord.NewEmbed().
		WithTitle(title).
		WithColor(0x2b2d31).
		WithDescription(fmt.Sprintf("%s vs %s\n\n%s", names[0], names[1], lines.String()))
}

// resultTitle is a finished fight's outcome in readable text.
func resultTitle(r models.PveResult) string {
	switch r {
	case models.PveResultWin:
		return "won!"
	case models.PveResultLoss:
		return "lost"
	case models.PveResultDraw:
		return "a draw"
	case models.PveResultFled:
		return "you fled"
	case models.PveResultTimeout:
		return "the fight ran out of time"
	}
	return string(r)
}

// ChooseRow is the fight message's single button.
func ChooseRow(f *models.PveFight) discord.LayoutComponent {
	return discord.NewActionRow(
		discord.NewPrimaryButton("Choose move", fmt.Sprintf("/grimm/%s/choose", f.ID)),
	)
}

// PickRow is the ephemeral move picker: one button per legal choice, with
// the turn in the custom id so a stale picker cannot replay an old turn.
func PickRow(f *models.PveFight, turn int, choices []duel.Choice) []discord.LayoutComponent {
	def := cards.Cards[f.Fighters.V[0].CardType]
	var rows []discord.LayoutComponent
	var row []discord.InteractiveComponent
	for _, c := range choices {
		customID := fmt.Sprintf("/grimm/%s/pick/%d/%s", f.ID, turn, duels.ChoiceString(c))
		row = append(row, discord.NewSecondaryButton(choiceLabel(def, c), customID))
		if len(row) == 5 {
			rows = append(rows, discord.NewActionRow(row...))
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, discord.NewActionRow(row...))
	}
	return rows
}

// messageUpdate is the fight's public message for its status. Every status
// sets its components explicitly: an omitted list would leave the previous
// button on the message, so a finished fight clears it. A nil fight draws
// the embed without the fighter fields.
func messageUpdate(f *models.PveFight, fight *duel.Fight, events []duel.Event, notes []string) discord.MessageUpdate {
	if f.Status == models.PveActive {
		return discord.NewMessageUpdate().
			WithEmbeds(FightEmbed(f, fight, events, notes)).
			WithComponents(ChooseRow(f))
	}
	// A non-nil empty slice is what serialises to "components":[]; calling
	// WithComponents() with no arguments passes nil, sends null and keeps
	// the old buttons.
	return discord.NewMessageUpdate().
		WithEmbeds(OutcomeEmbed(f, events, notes)).
		WithComponents([]discord.LayoutComponent{}...)
}

// restRenderer is the Renderer over the Discord REST client: it edits the
// fight's public message in place.
type restRenderer struct {
	e *Engine
}

// NewRenderer attaches the REST message updater to the engine.
func NewRenderer(e *Engine) Renderer { return &restRenderer{e: e} }

// UpdateMessage redraws the fight's public message from the row.
func (r *restRenderer) UpdateMessage(ctx context.Context, f *models.PveFight, events []duel.Event, notes []string) {
	if f.ChannelID == "" || f.MessageID == "" {
		return
	}

	var fight *duel.Fight
	if f.Status == models.PveActive {
		var err error
		fight, err = r.e.cache.Get(f)
		if err != nil {
			// The message refresh is best-effort; the fight is being ended
			// by the same code path.
			slog.Warn("could not rebuild fight for render", "err", err, "fight_id", f.ID)
			fight = nil
		}
	}
	update := messageUpdate(f, fight, events, notes)

	channel, err := snowflake.Parse(f.ChannelID)
	if err != nil {
		return
	}
	message, err := snowflake.Parse(f.MessageID)
	if err != nil {
		return
	}
	if _, err := r.e.deps.Client.Rest.UpdateMessage(channel, message, update); err != nil {
		r.e.log().Error("could not update grimm fight message", "err", err, "fight_id", f.ID)
	}
}
