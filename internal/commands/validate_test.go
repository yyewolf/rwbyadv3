package commands

import (
	"fmt"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"github.com/yyewolf/rwbyadv3/internal/builder"
)

func slash(create discord.SlashCommandCreate) builder.Command {
	return builder.Command{Create: create, Handler: func(e *handler.CommandEvent) error { return nil }}
}

func TestValidateCatchesEachMistake(t *testing.T) {
	long := strings.Repeat("x", 101)
	choices := make([]discord.ApplicationCommandOptionChoiceString, 26)
	for i := range choices {
		choices[i] = discord.ApplicationCommandOptionChoiceString{Name: fmt.Sprint(i), Value: fmt.Sprint(i)}
	}

	cases := []struct {
		name string
		cmd  builder.Command
		want string
	}{
		{"uppercase name", slash(discord.SlashCommandCreate{Name: "Help", Description: "d"}), "lowercase"},
		{"space in name", slash(discord.SlashCommandCreate{Name: "my cmd", Description: "d"}), "1-32"},
		{"name too long", slash(discord.SlashCommandCreate{Name: strings.Repeat("a", 33), Description: "d"}), "1-32"},
		{"empty description", slash(discord.SlashCommandCreate{Name: "a"}), "description is 0"},
		{"long description", slash(discord.SlashCommandCreate{Name: "a", Description: long}), "description is 101"},
		{"bad localized description", slash(discord.SlashCommandCreate{
			Name: "a", Description: "d",
			DescriptionLocalizations: map[discord.Locale]string{discord.LocaleFrench: long},
		}), "description (fr)"},
		{"no handler", builder.Command{Create: discord.SlashCommandCreate{Name: "a", Description: "d"}}, "nothing would answer"},
		{"required after optional", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionString{Name: "x", Description: "d"},
			discord.ApplicationCommandOptionString{Name: "y", Description: "d", Required: true},
		}}), "required option after an optional"},
		{"duplicate option", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionString{Name: "x", Description: "d"},
			discord.ApplicationCommandOptionInt{Name: "x", Description: "d"},
		}}), "duplicate option"},
		{"too many choices", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionString{Name: "x", Description: "d", Choices: choices},
		}}), "26 choices"},
		{"autocomplete with choices", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionString{Name: "x", Description: "d", Autocomplete: true, Choices: choices[:1]},
		}}), "autocomplete and choices"},
		{"subcommand mixed with option", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionSubCommand{Name: "s", Description: "d"},
			discord.ApplicationCommandOptionString{Name: "x", Description: "d"},
		}}), "mixes subcommands"},
		{"bad option inside a group", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionSubCommandGroup{Name: "g", Description: "d", Options: []discord.ApplicationCommandOptionSubCommand{
				{Name: "s", Description: long},
			}},
		}}), "/a > g > s: description is 101"},
		{"over 4000 characters", slash(discord.SlashCommandCreate{Name: "a", Description: "d", Options: func() []discord.ApplicationCommandOption {
			var opts []discord.ApplicationCommandOption
			for i := range 25 {
				opts = append(opts, discord.ApplicationCommandOptionSubCommand{Name: fmt.Sprint("s", i), Description: strings.Repeat("x", 100), Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{Name: "x", Description: strings.Repeat("x", 100)},
				}})
			}
			return opts
		}()}), "max 4000"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := Validate([]builder.Command{tc.cmd})
			for _, err := range errs {
				if strings.Contains(err.Error(), tc.want) {
					return
				}
			}
			t.Fatalf("want an error containing %q, got %v", tc.want, errs)
		})
	}
}

func TestValidateAcceptsAWellFormedCommand(t *testing.T) {
	cmd := slash(discord.SlashCommandCreate{
		Name: "shop", Description: "Buy things", Options: []discord.ApplicationCommandOption{
			discord.ApplicationCommandOptionSubCommandGroup{Name: "box", Description: "Boxes", Options: []discord.ApplicationCommandOptionSubCommand{
				{Name: "buy", Description: "Buy a box", Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{Name: "kind", Description: "Which box", Required: true},
					discord.ApplicationCommandOptionInt{Name: "amount", Description: "How many"},
				}},
			}},
			discord.ApplicationCommandOptionSubCommand{Name: "list", Description: "See the shop"},
		},
	})
	if errs := Validate([]builder.Command{cmd}); len(errs) > 0 {
		t.Fatal(errs)
	}
}

func TestFilterValidDropsOnlyTheBrokenCommands(t *testing.T) {
	good := slash(discord.SlashCommandCreate{Name: "good", Description: "d"})
	bad := slash(discord.SlashCommandCreate{Name: "bad", Description: strings.Repeat("x", 101)})
	dup := slash(discord.SlashCommandCreate{Name: "good", Description: "again"})

	valid, errs := filterValid([]builder.Command{good, bad, dup})
	if len(valid) != 1 || valid[0].Create.Description != "d" {
		t.Fatalf("want only the first /good kept, got %+v", valid)
	}
	if len(errs) != 2 {
		t.Fatalf("want 2 errors (bad, duplicate good), got %v", errs)
	}
}

func TestFilterValidCapsGlobalCommands(t *testing.T) {
	var cmds []builder.Command
	for i := range maxGlobalCommands + 3 {
		cmds = append(cmds, slash(discord.SlashCommandCreate{Name: fmt.Sprint("c", i), Description: "d"}))
	}
	valid, errs := filterValid(cmds)
	if len(valid) != maxGlobalCommands || len(errs) != 3 {
		t.Fatalf("want %d kept and 3 errors, got %d and %d", maxGlobalCommands, len(valid), len(errs))
	}
}
