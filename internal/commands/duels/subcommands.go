package duels

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/commands/ui"
	eng "github.com/yyewolf/rwbyadv3/internal/duels"
	"github.com/yyewolf/rwbyadv3/internal/embedv2"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// Challenge handles /duel challenge @player: it opens a pending duel and
// posts the public challenge message with Accept and Decline buttons.
func (cmd *duelsCommand) Challenge(event *handler.CommandEvent) error {
	target := event.SlashCommandInteractionData().User("player")
	user := event.User().ID.String()

	if guildID := event.GuildID(); guildID != nil {
		setting, err := cmd.deps.DB.GuildSettingFor(event.Ctx, guildID.String())
		if err != nil {
			return err
		}
		if !setting.DuelsEnabled {
			return event.CreateMessage(ui.Ephemeral("Duels are disabled in this server."))
		}
	}

	if target.ID.String() == user {
		return event.CreateMessage(ui.Ephemeral("You cannot challenge yourself."))
	}
	if target.Bot {
		return event.CreateMessage(ui.Ephemeral("You cannot challenge a bot."))
	}

	challenger, err := cmd.deps.DB.LoadPlayer(event.Ctx, event.User().ID, models.WithSelectedCard)
	if err != nil {
		return err
	}
	if challenger.SelectedCard == nil {
		return event.CreateMessage(ui.Ephemeral("Select a card with /select first."))
	}

	opponent, err := cmd.deps.DB.LoadPlayer(event.Ctx, target.ID, models.WithSelectedCard)
	if err != nil {
		if err == models.ErrNoPlayer {
			return event.CreateMessage(ui.Ephemeral(mention(target.ID.String()) + " has not started their adventure yet."))
		}
		return err
	}
	if opponent.SelectedCard == nil {
		return event.CreateMessage(ui.Ephemeral(mention(target.ID.String()) + " has no selected card."))
	}

	e := cmd.engine()
	if open, err := e.OpenDuel(event.Ctx, user); err != nil {
		return err
	} else if open != nil {
		return event.CreateMessage(ui.Ephemeral("You already have a duel in progress."))
	}
	if open, err := e.OpenDuel(event.Ctx, target.ID.String()); err != nil {
		return err
	} else if open != nil {
		return event.CreateMessage(ui.Ephemeral(mention(target.ID.String()) + " already has a duel in progress."))
	}

	d, err := e.CreateChallenge(event.Ctx, challenger, opponent)
	if err != nil {
		return err
	}

	if err := event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(eng.ChallengeEmbed(d)).
		AddComponents(eng.AcceptDeclineRow(d))),
	); err != nil {
		return err
	}

	msg, err := event.GetInteractionResponse()
	if err != nil {
		return err
	}

	if err := e.SetMessage(event.Ctx, d.ID, msg.ChannelID.String(), msg.ID.String()); err != nil {
		return err
	}
	e.ScheduleExpire(event.Ctx, d)

	return nil
}

// Forfeit handles /duel forfeit.
func (cmd *duelsCommand) Forfeit(event *handler.CommandEvent) error {
	e := cmd.engine()
	open, err := e.OpenDuel(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	if open == nil || open.Status != models.DuelActive {
		return event.CreateMessage(ui.Ephemeral("You have no active duel."))
	}

	if _, _, err := e.Forfeit(event.Ctx, open.ID, event.User().ID.String()); err != nil {
		if msg := friendly(err); msg != "" {
			return event.CreateMessage(ui.Ephemeral(msg))
		}
		return err
	}

	return event.CreateMessage(ui.Ephemeral("You forfeited your duel."))
}

// Status handles /duel status: it re-posts the current state of the active
// duel, so it does not stay scrolled away.
func (cmd *duelsCommand) Status(event *handler.CommandEvent) error {
	e := cmd.engine()
	open, err := e.OpenDuel(event.Ctx, event.User().ID.String())
	if err != nil {
		return err
	}
	if open == nil {
		return event.CreateMessage(ui.Ephemeral("You have no duel in progress."))
	}

	if open.Status == models.DuelActive {
		fight, err := e.Fight(open)
		if err != nil {
			return err
		}
		return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
			AddEmbeds(eng.FightEmbed(open, fight, nil)).
			AddComponents(eng.JoinRow(open))),
		)
	}

	// Still waiting for the challenged player.
	return event.CreateMessage(embedv2.Apply(discord.NewMessageCreate().
		AddEmbeds(eng.ChallengeEmbed(open)).
		AddComponents(eng.AcceptDeclineRow(open))),
	)
}
