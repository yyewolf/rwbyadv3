package commands

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"

	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

// syncBackoff is how long Sync waits before each retry. A deploy that
// cannot reach Discord keeps trying for about seven minutes, then gives up
// until the next restart.
var syncBackoff = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute}

// setCommands overwrites the global commands; the tests swap it out.
type setCommands func([]discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error)

// Sync pushes cmds to Discord as the bot's global commands and stores the
// mentions of the commands Discord kept. Invalid commands are logged and left
// out, so one broken definition no longer takes every command down with it.
// Network and server errors are retried with backoff; a request Discord
// refuses outright is not, since sending it again changes nothing.
func Sync(ctx context.Context, d *deps.Deps, cmds []builder.Command) error {
	set := func(creates []discord.ApplicationCommandCreate) ([]discord.ApplicationCommand, error) {
		// The bulk overwrite must carry the Activity's Entry Point command:
		// Discord refuses the whole request (50240) when it would delete it.
		existing, err := d.Client.Rest.GetGlobalCommands(d.Client.ApplicationID, true)
		if err != nil {
			return nil, err
		}
		return d.Client.Rest.SetGlobalCommands(d.Client.ApplicationID, keepEntryPoints(creates, existing))
	}
	registered, err := syncWith(ctx, cmds, set, syncBackoff)
	if err != nil {
		return err
	}
	d.SetCommandMentions(Mentions(registered))
	return nil
}

func syncWith(ctx context.Context, cmds []builder.Command, set setCommands, backoff []time.Duration) ([]discord.ApplicationCommand, error) {
	valid, errs := filterValid(cmds)
	for _, err := range errs {
		slog.Error("command left out of registration", "err", err)
	}

	creates := make([]discord.ApplicationCommandCreate, 0, len(valid))
	for _, cmd := range valid {
		creates = append(creates, cmd.Create)
	}

	for attempt := 0; ; attempt++ {
		registered, err := set(creates)
		if err == nil {
			slog.Info("commands registered", "count", len(registered), "left_out", len(errs))
			return registered, nil
		}

		var restErr *rest.Error
		if errors.As(err, &restErr) && !retryable(restErr) {
			slog.Error("Discord refused the commands", "err", err, "errors", string(restErr.Errors))
			return nil, err
		}
		if attempt >= len(backoff) {
			slog.Error("giving up on registering commands", "err", err, "attempts", attempt+1)
			return nil, err
		}

		wait := backoff[attempt]
		slog.Warn("could not register commands, retrying", "err", err, "attempt", attempt+1, "in", wait)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Public lists the commands to show outside Discord: the ones Sync registers,
// without the bot owner's.
func Public(cmds []builder.Command) []discord.SlashCommandCreate {
	valid, _ := filterValid(cmds)
	var public []discord.SlashCommandCreate
	for _, cmd := range valid {
		if cmd.Menu != "Admin" {
			public = append(public, cmd.Create)
		}
	}
	return public
}

// keepEntryPoints appends to creates the Entry Point commands already
// registered on Discord that creates does not define itself, so a bulk
// overwrite leaves the Activity's launch command in place.
func keepEntryPoints(creates []discord.ApplicationCommandCreate, existing []discord.ApplicationCommand) []discord.ApplicationCommandCreate {
	for _, c := range creates {
		if c.Type() == discord.ApplicationCommandTypePrimaryEntryPoint {
			return creates
		}
	}
	out := creates
	for _, c := range existing {
		ep, ok := c.(discord.EntryPointCommand)
		if !ok {
			continue
		}
		nsfw := ep.NSFW()
		out = append(out, discord.EntryPointCommandCreate{
			Name:              ep.Name(),
			NameLocalizations: ep.NameLocalizations(),
			IntegrationTypes:  ep.IntegrationTypes(),
			Contexts:          ep.Contexts(),
			NSFW:              &nsfw,
			Handler:           ep.Handler,
		})
	}
	return out
}

// retryable reports whether Discord's answer may change on a second try:
// rate limits and server errors may, a 4xx about the payload will not.
func retryable(err *rest.Error) bool {
	if err.Response == nil {
		return true
	}
	code := err.Response.StatusCode
	return code == http.StatusTooManyRequests || code >= 500
}

// Mentions maps "name", "name sub" and "name group sub" to the clickable
// mention of every slash command Discord registered.
func Mentions(registered []discord.ApplicationCommand) map[string]string {
	mentions := make(map[string]string)
	for _, c := range registered {
		command, ok := c.(discord.SlashCommand)
		if !ok {
			continue
		}
		mentions[command.Name()] = command.Mention()

		for _, opt := range command.Options {
			switch opt := opt.(type) {
			case discord.ApplicationCommandOptionSubCommandGroup:
				path := command.Name() + " " + opt.Name
				mentions[path] = discord.SlashCommandMention(command.ID(), path)
				for _, sub := range opt.Options {
					subPath := path + " " + sub.Name
					mentions[subPath] = discord.SlashCommandMention(command.ID(), subPath)
				}
			case discord.ApplicationCommandOptionSubCommand:
				path := command.Name() + " " + opt.Name
				mentions[path] = discord.SlashCommandMention(command.ID(), path)
			}
		}
	}
	return mentions
}
