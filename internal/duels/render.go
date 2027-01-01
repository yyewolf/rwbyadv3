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
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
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

// fighterLine is one fighter's compact line: name and Health.
func fighterLine(name string, view duel.FighterView) string {
	return fmt.Sprintf("**%s** %s %d/%d", name, Bar(view.Health, view.MaxHealth), view.Health, view.MaxHealth)
}

// FightEmbed renders an active duel as a compact live score: the turn, one
// line per fighter and when the turn ends. The fight itself plays in the
// Activity. A nil fight, while it is still being rebuilt, gives no fighter
// lines.
func FightEmbed(d *models.Duel, fight *duel.Fight, notes []string) discord.Embed {
	names := fighterNames(d)

	var desc strings.Builder
	fmt.Fprintf(&desc, "Turn %d, ends <t:%d:R>\n", len(d.Choices.V)+1, d.TurnDeadline.Unix())
	if fight != nil {
		desc.WriteString("\n")
		desc.WriteString(fighterLine(names[0], fight.Snapshot(duel.SideA)) + "\n")
		desc.WriteString(fighterLine(names[1], fight.Snapshot(duel.SideB)) + "\n")
	}
	for _, note := range notes {
		desc.WriteString("> " + note + "\n")
	}

	return discord.NewEmbed().
		WithTitle(fmt.Sprintf("⚔️ %s vs %s", names[0], names[1])).
		WithColor(0x2b2d31).
		WithDescription(desc.String())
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
// A non-nil recap adds its one-line summary to a finished duel.
func OutcomeEmbed(d *models.Duel, notes []string, recap *Recap) discord.Embed {
	names := fighterNames(d)
	embed := discord.NewEmbed().WithColor(0x2b2d31)

	switch d.Status {
	case models.DuelDeclined:
		embed = embed.WithTitle("⚔️ Duel declined").
			WithDescriptionf("<@%s> declined <@%s>'s challenge.", d.OpponentID, d.ChallengerID)
	case models.DuelExpired:
		embed = embed.WithTitle("⚔️ Duel expired").
			WithDescriptionf("<@%s> never answered <@%s>'s challenge.", d.OpponentID, d.ChallengerID)
	default:
		reason := "the duel ended"
		if d.EndReason != nil {
			reason = endReasonText(*d.EndReason)
		}
		var title, desc string
		if d.WinnerID == nil {
			title = "⚔️ Duel: a draw!"
			desc = fmt.Sprintf("%s vs %s: %s.", names[0], names[1], reason)
		} else {
			winner := d.ChallengerID
			winnerName := names[0]
			if d.OpponentID == *d.WinnerID {
				winner, winnerName = d.OpponentID, names[1]
			}
			title = "⚔️ Duel: " + winnerName + " wins!"
			desc = fmt.Sprintf("<@%s> wins: %s.", winner, reason)
		}

		var lines strings.Builder
		for _, note := range notes {
			lines.WriteString("> " + note + "\n")
		}
		if recap != nil {
			desc += "\n" + RecapLine(d, *recap)
		}
		embed = embed.WithTitle(title).WithDescription(desc + "\n\n" + lines.String())
	}
	return embed
}

// attackName is an attack's display name on a fighter's card, falling back
// to the id made readable.
func attackName(def *cards.Card, id string) string {
	if def != nil {
		if def.Semblance != nil && id == choiceSemblance {
			return "Semblance"
		}
		for _, atk := range def.Attacks {
			if atk.ID == id {
				return atk.Name
			}
		}
	}
	return prettyName(id)
}

// RecapLine is the finished duel's one-line summary, like
// "Clashes won 3 to 1, biggest hit Petal Dash 84". With no hit landed, the
// biggest hit part is left out.
func RecapLine(d *models.Duel, r Recap) string {
	line := fmt.Sprintf("Clashes won %d to %d", r.ClashesWon[0], r.ClashesWon[1])
	if r.BiggestHit.Amount > 0 {
		var def *cards.Card
		if side := r.BiggestHit.Side; side >= 0 && side < len(d.Fighters.V) {
			def = cards.Cards[d.Fighters.V[side].CardType]
		}
		line += fmt.Sprintf(", biggest hit %s %d", attackName(def, r.BiggestHit.Attack), r.BiggestHit.Amount)
	}
	return line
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

// choiceLabel is a choice's display name: the attack's name, or the
// semblance with its Aura cost.
func choiceLabel(def *cards.Card, c duel.Choice) string {
	if c.Semblance {
		if sb := def.Semblance; sb != nil && sb.AuraCost > 0 {
			return fmt.Sprintf("Semblance (%d aura)", sb.AuraCost)
		}
		return "Semblance"
	}
	return attackName(def, c.Attack)
}

// JoinRow is the fight message's single button: it launches the Activity.
func JoinRow(d *models.Duel) discord.LayoutComponent {
	return discord.NewActionRow(
		discord.NewPrimaryButton("Join duel", fmt.Sprintf("/duel/%s/join", d.ID)),
	)
}

// messageUpdate is the duel's public message for its status. Every status
// sets its components explicitly: an omitted list would leave the previous
// buttons on the message, so a finished duel clears them.
func messageUpdate(d *models.Duel, fight *duel.Fight, notes []string, recap *Recap) discord.MessageUpdate {
	switch d.Status {
	case models.DuelPending:
		return embedv2.ApplyUpdate(discord.NewMessageUpdate().
			WithEmbeds(ChallengeEmbed(d)).
			WithComponents(AcceptDeclineRow(d)))
	case models.DuelActive:
		return embedv2.ApplyUpdate(discord.NewMessageUpdate().
			WithEmbeds(FightEmbed(d, fight, notes)).
			WithComponents(JoinRow(d)))
	}
	// A non-nil empty slice serialises to "components":[]: embedv2 turns it
	// into the container without rows, which clears the buttons while
	// keeping the message a valid Components V2 message.
	return embedv2.ApplyUpdate(discord.NewMessageUpdate().
		WithEmbeds(OutcomeEmbed(d, notes, recap)).
		WithComponents([]discord.LayoutComponent{}...))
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

	var fight *duel.Fight
	if d.Status == models.DuelActive {
		var err error
		if fight, err = r.e.Fight(d); err != nil {
			// The message refresh is best-effort; the duel is being ended
			// by the same code path.
			slog.Warn("could not rebuild fight for render", "err", err, "duel_id", d.ID)
			fight = nil
		}
	}
	update := messageUpdate(d, fight, notes, r.recap(d))

	channel, err := snowflake.Parse(d.ChannelID)
	if err != nil {
		return
	}
	message, err := snowflake.Parse(d.MessageID)
	if err != nil {
		return
	}
	if _, err := r.e.deps.Discord.UpdateMessage(channel, message, update); err != nil {
		r.e.log().Error("could not update duel message", "err", err, "duel_id", d.ID)
	}
}

// recap sums up a finished duel, nil when it was not fought or cannot be
// replayed; the message is still drawn then.
func (r *restRenderer) recap(d *models.Duel) *Recap {
	if d.Status != models.DuelFinished {
		return nil
	}
	log, err := Replay(r.e.Library(), d)
	if err != nil {
		slog.Warn("could not replay duel for recap", "err", err, "duel_id", d.ID)
		return nil
	}
	recap := RecapOf(log)
	return &recap
}
