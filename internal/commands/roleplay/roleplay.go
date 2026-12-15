// Package roleplay is /rp and /roll: speak as one of your cards and roll
// dice during roleplay.
package roleplay

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

const menuName = "Roleplay"

// Commands returns the roleplay commands.
func Commands(deps *deps.Deps) []builder.Command {
	return []builder.Command{
		RollCommand(deps),
		RPCommand(deps),
	}
}

// ephemeral is a short ephemeral message.
func ephemeral(content string) discord.MessageCreate {
	return noMentions(discord.NewMessageCreate().WithContent(content).WithEphemeral(true))
}

// public is a message everyone in the channel sees.
func public(content string) discord.MessageCreate {
	return noMentions(discord.NewMessageCreate().WithContent(content))
}

// noMentions keeps every message this package sends from pinging anyone.
func noMentions(m discord.MessageCreate) discord.MessageCreate {
	return m.WithAllowedMentions(&discord.AllowedMentions{})
}
