package duels

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// barSegments is how wide a Health or Aura bar is.
const barSegments = 10

// Bar renders a value as a text bar, e.g. ▰▰▰▰▰▰▱▱▱▱.
func Bar(value, max int) string {
	if max <= 0 {
		return strings.Repeat("▱", barSegments)
	}
	filled := value * barSegments / max
	if filled < 0 {
		filled = 0
	}
	if filled > barSegments {
		filled = barSegments
	}
	return strings.Repeat("▰", filled) + strings.Repeat("▱", barSegments-filled)
}

// prettyName turns an attack id into readable text: petal_dash → Petal Dash.
func prettyName(id string) string {
	if id == choiceSemblance {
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

// Render turns one turn's engine events into short lines. names are the two
// fighters' display names, indexed by side.
func Render(events []duel.Event, names [2]string) []string {
	var out []string
	name := func(s duel.Side) string {
		if int(s) < len(names) {
			return names[s]
		}
		return fmt.Sprintf("Fighter %d", s)
	}
	for _, ev := range events {
		switch ev.Kind {
		case duel.EventTurn:
			out = append(out, fmt.Sprintf("__Turn %d__", ev.Turn))
		case duel.EventAction:
			out = append(out, fmt.Sprintf("%s uses **%s**", name(ev.Actor), prettyName(ev.Attack)))
		case duel.EventStunned:
			out = append(out, fmt.Sprintf("%s is stunned!", name(ev.Actor)))
		case duel.EventDodge:
			out = append(out, fmt.Sprintf("%s dodges %s!", name(ev.Actor), prettyName(ev.Attack)))
		case duel.EventDamage:
			out = append(out, fmt.Sprintf("%s takes **%d** damage (%d aura, %d health)", name(ev.Target), ev.Amount, ev.AuraDamage, ev.HealthDamage))
		case duel.EventHeal:
			out = append(out, fmt.Sprintf("%s heals **%d**", name(ev.Target), ev.Amount))
		case duel.EventAura:
			if ev.Amount >= 0 {
				out = append(out, fmt.Sprintf("%s gains **%d** aura", name(ev.Target), ev.Amount))
			} else {
				out = append(out, fmt.Sprintf("%s loses **%d** aura", name(ev.Target), -ev.Amount))
			}
		case duel.EventStatus:
			out = append(out, fmt.Sprintf("%s gains **%s**", name(ev.Target), prettyName(ev.Status)))
		case duel.EventExpire:
			out = append(out, fmt.Sprintf("%s's %s wears off", name(ev.Target), prettyName(ev.Status)))
		case duel.EventLog:
			out = append(out, ev.Text)
		case duel.EventKnockout:
			out = append(out, fmt.Sprintf("**%s is knocked out!**", name(ev.Target)))
		case duel.EventEnd:
			out = append(out, "The duel is over.")
		}
	}
	return out
}

// fighterName is a fighter snapshot's display name.
func fighterName(s models.DuelFighter) string {
	if def := cards.Cards[s.CardType]; def != nil {
		return def.Name
	}
	return s.CardType
}

// fighterNames is both fighters' display names.
func fighterNames(d *models.Duel) [2]string {
	var out [2]string
	for i, s := range d.Fighters.V {
		if i < 2 {
			out[i] = fighterName(s)
		}
	}
	return out
}

// statusLine renders one active status.
func statusLine(s duel.StatusView) string {
	line := prettyName(s.Name)
	if s.Strength > 0 {
		line += fmt.Sprintf(" %d%%", s.Strength)
	}
	if s.Turns > 0 {
		line += fmt.Sprintf(" (%dt)", s.Turns)
	}
	return line
}

// fighterField is one fighter's embed field: level, rarity, bars, statuses.
func fighterField(name string, level int64, rarity string, view duel.FighterView) discord.EmbedField {
	var b strings.Builder
	fmt.Fprintf(&b, "Level %d %s\n", level, rarity)
	fmt.Fprintf(&b, "Health %s %d/%d\n", Bar(view.Health, view.MaxHealth), view.Health, view.MaxHealth)
	fmt.Fprintf(&b, "Aura %s %d/%d\n", Bar(view.Aura, view.MaxAura), view.Aura, view.MaxAura)
	if len(view.Statuses) > 0 {
		parts := make([]string, len(view.Statuses))
		for i, s := range view.Statuses {
			parts[i] = statusLine(s)
		}
		fmt.Fprintf(&b, "%s", strings.Join(parts, ", "))
	}
	inline := true
	return discord.EmbedField{Name: name, Value: b.String(), Inline: &inline}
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

// FightEmbed renders an active duel: both fighters, the bars, the turn and
// the last turn's events.
func FightEmbed(d *models.Duel, fight *duel.Fight, events []duel.Event, notes []string) discord.Embed {
	names := fighterNames(d)
	turn := len(d.Choices.V) + 1

	title := fmt.Sprintf("⚔️ %s vs %s", names[0], names[1])
	var desc strings.Builder
	for _, line := range lastLines(Render(events, names), maxEventLines) {
		desc.WriteString(line + "\n")
	}
	for _, note := range notes {
		desc.WriteString("> " + note + "\n")
	}

	embed := discord.NewEmbed().
		WithTitle(title).
		WithColor(0x2b2d31).
		WithDescriptionf("Turn %d\n\n%s", turn, desc.String())

	embed.AddFields(FighterFields(d.Fighters.V, names, fight)...)
	return embed
}

// FighterFields is both fighters' embed fields: level, rarity, bars and
// statuses. A nil fight, while a fight is still being rebuilt, gives no
// fields.
func FighterFields(snaps []models.DuelFighter, names [2]string, fight *duel.Fight) []discord.EmbedField {
	if fight == nil {
		return nil
	}
	views := [2]duel.FighterView{fight.Snapshot(duel.SideA), fight.Snapshot(duel.SideB)}
	var out []discord.EmbedField
	for i, snap := range snaps {
		if i >= 2 {
			break
		}
		rarity := rarityString(snap.Rarity, snap.Buffs)
		out = append(out, fighterField(names[i], snap.Level, rarity, views[i]))
	}
	return out
}

// rarityString is a snapshot's rarity, like the cards' RarityString.
func rarityString(rarity, buffs int) string {
	var x string
	switch rarity {
	case 0:
		x = "□ Common"
	case 1:
		x = "◇ Uncommon"
	case 2:
		x = "♡ Rare"
	case 3:
		x = "♤ Very Rare"
	case 4:
		x = "♧ Legendary"
	case 5:
		x = "☆ Collector"
	}
	for i := 0; i < buffs; i++ {
		x += "+"
	}
	return x
}

// ChallengeEmbed is the challenge message waiting for an answer.
func ChallengeEmbed(d *models.Duel) discord.Embed {
	return discord.NewEmbed().
		WithTitle("⚔️ Duel challenge").
		WithDescriptionf(
			"<@%s> challenges <@%s>!\nAccept to fight with your selected card. You have %d minutes.",
			d.ChallengerID, d.OpponentID, int(ChallengeTimeout.Minutes()),
		).
		WithColor(0x2b2d31)
}

// OutcomeEmbed renders a finished, declined or expired duel.
func OutcomeEmbed(d *models.Duel, events []duel.Event, notes []string) discord.Embed {
	names := fighterNames(d)
	embed := discord.NewEmbed().WithColor(0x2b2d31)

	switch d.Status {
	case models.DuelDeclined:
		embed.WithTitle("⚔️ Duel declined").
			WithDescriptionf("<@%s> declined <@%s>'s challenge.", d.OpponentID, d.ChallengerID)
	case models.DuelExpired:
		embed.WithTitle("⚔️ Duel expired").
			WithDescriptionf("<@%s> never answered <@%s>'s challenge.", d.OpponentID, d.ChallengerID)
	default:
		reason := "the duel ended"
		if d.EndReason != nil {
			reason = endReasonText(*d.EndReason)
		}
		var title, desc string
		if d.WinnerID == nil {
			title = "⚔️ Duel — a draw!"
			desc = fmt.Sprintf("%s vs %s: %s.", names[0], names[1], reason)
		} else {
			winner := d.ChallengerID
			winnerName := names[0]
			if d.OpponentID == *d.WinnerID {
				winner, winnerName = d.OpponentID, names[1]
			}
			title = "⚔️ Duel — " + winnerName + " wins!"
			desc = fmt.Sprintf("<@%s> wins: %s.", winner, reason)
		}

		var lines strings.Builder
		for _, line := range lastLines(Render(events, names), maxEventLines) {
			lines.WriteString(line + "\n")
		}
		for _, note := range notes {
			lines.WriteString("> " + note + "\n")
		}
		embed.WithTitle(title).WithDescription(desc + "\n\n" + lines.String())
	}
	return embed
}

// endReasonText is an end reason in readable text.
func endReasonText(r models.DuelEndReason) string {
	switch r {
	case models.DuelEndKnockout:
		return "knockout"
	case models.DuelEndTurnCap:
		return "the turn cap was reached"
	case models.DuelEndForfeit:
		return "their opponent forfeited"
	case models.DuelEndTimeout:
		return "their opponent missed too many turns"
	case models.DuelEndScriptError:
		return "the fight could not continue"
	}
	return string(r)
}

// AcceptDeclineRow is the challenge message's buttons.
func AcceptDeclineRow(d *models.Duel) discord.LayoutComponent {
	return discord.NewActionRow(
		discord.NewPrimaryButton("Accept", fmt.Sprintf("/duel/%s/accept", d.ID)),
		discord.NewDangerButton("Decline", fmt.Sprintf("/duel/%s/decline", d.ID)),
	)
}

// ChooseRow is the fight message's single button.
func ChooseRow(d *models.Duel) discord.LayoutComponent {
	return discord.NewActionRow(
		discord.NewPrimaryButton("Choose move", fmt.Sprintf("/duel/%s/choose", d.ID)),
	)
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

// ChoiceRow is the ephemeral move picker: one button per legal choice.
func ChoiceRow(d *models.Duel, side Side, choices []duel.Choice) []discord.LayoutComponent {
	def := cards.Cards[d.Fighters.V[side].CardType]
	var rows []discord.LayoutComponent
	var row []discord.InteractiveComponent
	for _, c := range choices {
		row = append(row, discord.NewSecondaryButton(choiceLabel(def, c), fmt.Sprintf("/duel/%s/pick/%s", d.ID, ChoiceString(c))))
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

// restRenderer is the Renderer over the Discord REST client: it edits the
// duel's public message in place.
type restRenderer struct {
	e *Engine
}

// NewRenderer attaches the REST message updater to the engine.
func NewRenderer(e *Engine) Renderer { return &restRenderer{e: e} }

// UpdateMessage redraws the duel's public message from the row.
func (r *restRenderer) UpdateMessage(ctx context.Context, d *models.Duel, events []duel.Event, notes []string) {
	if d.ChannelID == "" || d.MessageID == "" {
		return
	}

	update := discord.NewMessageUpdate()
	switch d.Status {
	case models.DuelPending:
		update.AddEmbeds(ChallengeEmbed(d)).
			AddComponents(AcceptDeclineRow(d))
	case models.DuelActive:
		fight, err := r.e.cache.Get(d)
		if err != nil {
			// The message refresh is best-effort; the duel is being ended
			// by the same code path.
			slog.Warn("could not rebuild fight for render", "err", err, "duel_id", d.ID)
			update.AddEmbeds(FightEmbed(d, nil, events, notes)).
				AddComponents(ChooseRow(d))
		} else {
			update.AddEmbeds(FightEmbed(d, fight, events, notes)).
				AddComponents(ChooseRow(d))
		}
	default:
		update.AddEmbeds(OutcomeEmbed(d, events, notes))
	}

	channel, err := snowflake.Parse(d.ChannelID)
	if err != nil {
		return
	}
	message, err := snowflake.Parse(d.MessageID)
	if err != nil {
		return
	}
	if _, err := r.e.deps.Client.Rest.UpdateMessage(channel, message, update); err != nil {
		r.e.log().Error("could not update duel message", "err", err, "duel_id", d.ID)
	}
}
