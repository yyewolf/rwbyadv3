package commands

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yyewolf/rwbyadv3/internal/builder"
)

// Discord's limits for chat input commands:
// https://discord.com/developers/docs/interactions/application-commands
const (
	maxGlobalCommands = 100
	maxOptions        = 25
	maxChoices        = 25
	maxDescription    = 100
	maxChoiceName     = 100
	maxChoiceValue    = 100
	maxCommandChars   = 4000
)

var namePattern = regexp.MustCompile(`^[-_'\p{L}\p{N}\p{Devanagari}\p{Thai}]{1,32}$`)

const (
	optionSubCommand      = 1
	optionSubCommandGroup = 2
	optionString          = 3
)

// wireOption is a command or an option as Discord receives it. Reading the
// JSON disgo sends covers every option type the same way.
type wireOption struct {
	Type                     int               `json:"type"`
	Name                     string            `json:"name"`
	NameLocalizations        map[string]string `json:"name_localizations"`
	Description              string            `json:"description"`
	DescriptionLocalizations map[string]string `json:"description_localizations"`
	Required                 bool              `json:"required"`
	Autocomplete             bool              `json:"autocomplete"`
	Choices                  []wireChoice      `json:"choices"`
	Options                  []wireOption      `json:"options"`
}

type wireChoice struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// Validate checks every command against Discord's limits and returns one
// error per problem found. Discord rejects the whole bulk overwrite when a
// single command breaks one of them.
func Validate(cmds []builder.Command) []error {
	_, errs := filterValid(cmds)
	return errs
}

// filterValid splits cmds into the commands Discord will accept and the
// errors that rule the others out. A command is dropped whole when any part
// of it is invalid; of two commands with one name, the second is dropped.
func filterValid(cmds []builder.Command) ([]builder.Command, []error) {
	var (
		valid []builder.Command
		errs  []error
		seen  = map[string]bool{}
	)
	for _, cmd := range cmds {
		cmdErrs := validateCommand(cmd)
		if seen[cmd.Create.Name] {
			cmdErrs = append(cmdErrs, fmt.Errorf("/%s: another command already has this name", cmd.Create.Name))
		}
		if len(cmdErrs) > 0 {
			errs = append(errs, cmdErrs...)
			continue
		}
		seen[cmd.Create.Name] = true
		valid = append(valid, cmd)
	}
	if len(valid) > maxGlobalCommands {
		for _, cmd := range valid[maxGlobalCommands:] {
			errs = append(errs, fmt.Errorf("/%s: over the %d global commands Discord allows", cmd.Create.Name, maxGlobalCommands))
		}
		valid = valid[:maxGlobalCommands]
	}
	return valid, errs
}

func validateCommand(cmd builder.Command) []error {
	path := "/" + cmd.Create.Name
	var errs []error
	if cmd.Handler == nil && cmd.Register == nil {
		errs = append(errs, fmt.Errorf("%s: no Handler and no Register, nothing would answer it", path))
	}

	raw, err := json.Marshal(cmd.Create)
	if err != nil {
		return append(errs, fmt.Errorf("%s: %w", path, err))
	}
	var root wireOption
	if err := json.Unmarshal(raw, &root); err != nil {
		return append(errs, fmt.Errorf("%s: %w", path, err))
	}

	errs = append(errs, checkNameAndDescription(path, root)...)
	errs = append(errs, checkOptions(path, root.Options, levelCommand)...)
	if n := countChars(root); n > maxCommandChars {
		errs = append(errs, fmt.Errorf("%s: names, descriptions and choices total %d characters (max %d)", path, n, maxCommandChars))
	}
	return errs
}

type level int

const (
	levelCommand level = iota
	levelGroup
	levelSubCommand
)

func checkOptions(path string, opts []wireOption, at level) []error {
	var errs []error
	if len(opts) > maxOptions {
		errs = append(errs, fmt.Errorf("%s: %d options (max %d)", path, len(opts), maxOptions))
	}

	names := map[string]bool{}
	nested, plain := 0, 0
	sawOptional := false
	for _, opt := range opts {
		optPath := path + " > " + opt.Name
		if names[opt.Name] {
			errs = append(errs, fmt.Errorf("%s: duplicate option name", optPath))
		}
		names[opt.Name] = true
		errs = append(errs, checkNameAndDescription(optPath, opt)...)

		switch opt.Type {
		case optionSubCommand:
			nested++
			if at == levelSubCommand {
				errs = append(errs, fmt.Errorf("%s: a subcommand cannot hold another subcommand", optPath))
			}
			errs = append(errs, checkOptions(optPath, opt.Options, levelSubCommand)...)
		case optionSubCommandGroup:
			nested++
			if at != levelCommand {
				errs = append(errs, fmt.Errorf("%s: subcommand groups only go at the top level", optPath))
			}
			for _, child := range opt.Options {
				if child.Type != optionSubCommand {
					errs = append(errs, fmt.Errorf("%s > %s: a subcommand group holds only subcommands", optPath, child.Name))
				}
			}
			errs = append(errs, checkOptions(optPath, opt.Options, levelGroup)...)
		default:
			plain++
			if at == levelGroup {
				errs = append(errs, fmt.Errorf("%s: a subcommand group holds only subcommands", optPath))
			}
			if opt.Required && sawOptional {
				errs = append(errs, fmt.Errorf("%s: required option after an optional one", optPath))
			}
			if !opt.Required {
				sawOptional = true
			}
			errs = append(errs, checkChoices(optPath, opt)...)
		}
	}
	if nested > 0 && plain > 0 {
		errs = append(errs, fmt.Errorf("%s: mixes subcommands with plain options", path))
	}
	return errs
}

func checkNameAndDescription(path string, o wireOption) []error {
	var errs []error
	errs = append(errs, checkName(path, "name", o.Name)...)
	for locale, name := range o.NameLocalizations {
		errs = append(errs, checkName(path, "name ("+locale+")", name)...)
	}
	errs = append(errs, checkDescription(path, "description", o.Description)...)
	for locale, desc := range o.DescriptionLocalizations {
		errs = append(errs, checkDescription(path, "description ("+locale+")", desc)...)
	}
	return errs
}

func checkName(path, field, name string) []error {
	if !namePattern.MatchString(name) {
		return []error{fmt.Errorf("%s: %s %q must be 1-32 letters, digits, - _ or '", path, field, name)}
	}
	if strings.ToLower(name) != name {
		return []error{fmt.Errorf("%s: %s %q must be lowercase", path, field, name)}
	}
	return nil
}

func checkDescription(path, field, desc string) []error {
	if n := utf8.RuneCountInString(desc); n < 1 || n > maxDescription {
		return []error{fmt.Errorf("%s: %s is %d characters (1-%d)", path, field, n, maxDescription)}
	}
	return nil
}

func checkChoices(path string, opt wireOption) []error {
	var errs []error
	if len(opt.Choices) > maxChoices {
		errs = append(errs, fmt.Errorf("%s: %d choices (max %d)", path, len(opt.Choices), maxChoices))
	}
	if opt.Autocomplete && len(opt.Choices) > 0 {
		errs = append(errs, fmt.Errorf("%s: autocomplete and choices cannot be used together", path))
	}
	for _, c := range opt.Choices {
		if n := utf8.RuneCountInString(c.Name); n < 1 || n > maxChoiceName {
			errs = append(errs, fmt.Errorf("%s: choice %q name is %d characters (1-%d)", path, c.Name, n, maxChoiceName))
		}
		if opt.Type == optionString {
			var v string
			if err := json.Unmarshal(c.Value, &v); err == nil && utf8.RuneCountInString(v) > maxChoiceValue {
				errs = append(errs, fmt.Errorf("%s: choice %q value is over %d characters", path, c.Name, maxChoiceValue))
			}
		}
	}
	return errs
}

// countChars adds up what Discord counts toward a command's 4000-character
// cap: every name, description, choice name and choice value.
func countChars(o wireOption) int {
	n := utf8.RuneCountInString(o.Name) + utf8.RuneCountInString(o.Description)
	for _, c := range o.Choices {
		n += utf8.RuneCountInString(c.Name) + utf8.RuneCount(trimQuotes(c.Value))
	}
	for _, child := range o.Options {
		n += countChars(child)
	}
	return n
}

func trimQuotes(raw json.RawMessage) []byte {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []byte(s)
	}
	return raw
}
