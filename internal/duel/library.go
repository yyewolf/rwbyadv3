package duel

import (
	"fmt"
	"sort"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// ScriptError is the error a card script produced: any Starlark error, or
// the step limit being exceeded. It aborts the fight with EndScriptError.
type ScriptError struct {
	CardID string
	Hook   string
	Turn   int
	Err    error
}

func (e *ScriptError) Error() string {
	return fmt.Sprintf("card %s: %s on turn %d: %v", e.CardID, e.Hook, e.Turn, e.Err)
}

func (e *ScriptError) Unwrap() error { return e.Err }

// fixedHooks are the built-in hook names a script may define, besides every
// attack's script name.
var fixedHooks = map[string]bool{
	"on_turn_start": true,
	"on_clash":      true,
	"before_hit":    true,
	"on_hit":        true,
	"on_damaged":    true,
	"on_death":      true,
	"semblance":     true,
}

// cardScript is one card's compiled program and its declared state defaults.
type cardScript struct {
	program *starlark.Program
	state   map[string]starlark.Value
}

// Library compiles every card's script once, at load time, and hands out
// fighters bound to their program.
type Library struct {
	cards   map[string]*cards.Card
	scripts map[string]*cardScript // by card id; only cards with scripts
	rules   Rules
}

// NewLibrary compiles and validates the script of every card that has one.
// A mistake in any card is a load error naming the card.
func NewLibrary(cs map[string]*cards.Card, rules Rules) (*Library, error) {
	l := &Library{
		cards:   cs,
		scripts: make(map[string]*cardScript),
		rules:   rules,
	}
	// Sorted ids keep load errors deterministic.
	ids := make([]string, 0, len(cs))
	for id := range cs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		card := cs[id]
		if card.ScriptSource == "" {
			// Without a script the semblance can only resolve through its
			// YAML fields.
			if card.Semblance != nil && !hasYAMLFields(card.Semblance) {
				return nil, fmt.Errorf("card %s: semblance has no script and none of power, heal, stun or effects", id)
			}
			// An attack cannot call a script the card does not have.
			for _, atk := range card.Attacks {
				if atk.Script != "" {
					return nil, fmt.Errorf("card %s: attack %q uses script %q but the card has no script", id, atk.ID, atk.Script)
				}
			}
			continue
		}
		script, err := compileCard(card)
		if err != nil {
			return nil, err
		}
		l.scripts[id] = script
	}
	return l, nil
}

// Fighter builds a fighter for the card, carrying its compiled program when
// the card has a script.
func (l *Library) Fighter(cardID string, stats cards.Stats) (Fighter, error) {
	card, ok := l.cards[cardID]
	if !ok {
		return Fighter{}, fmt.Errorf("duel: unknown card %q", cardID)
	}
	fighter := NewFighter(card, stats)
	if script, ok := l.scripts[cardID]; ok {
		fighter.program = script.program
		fighter.stateDefaults = script.state
	}
	return fighter, nil
}

// fileOptions is the scripting dialect: while and recursion are allowed —
// the step limit bounds both — but no set, no top-level control flow, no
// top-level reassignment, and no load.
var fileOptions = &syntax.FileOptions{
	While:     true,
	Recursion: true,
}

// compileCard parses, resolves and compiles one card's script, then checks
// the hook names against the card's attacks and semblance.
func compileCard(card *cards.Card) (*cardScript, error) {
	filename := card.Script
	if filename == "" {
		filename = card.ID + ".star"
	}

	// nil isPredeclared: the only builtins are the Starlark universe.
	file, program, err := starlark.SourceProgramOptions(fileOptions, filename, card.ScriptSource, func(string) bool { return false })
	if err != nil {
		return nil, fmt.Errorf("card %s: script %s: %w", card.ID, filename, err)
	}

	defs := make(map[string]bool)
	for _, stmt := range file.Stmts {
		switch s := stmt.(type) {
		case *syntax.DefStmt:
			defs[s.Name.Name] = true
		case *syntax.LoadStmt:
			return nil, fmt.Errorf("card %s: load is not allowed in card scripts", card.ID)
		}
	}

	hooks := make(map[string]bool, len(fixedHooks))
	for name := range fixedHooks {
		hooks[name] = true
	}
	for _, atk := range card.Attacks {
		if atk.Script != "" {
			hooks[atk.Script] = true
		}
	}

	for name := range defs {
		if strings.HasPrefix(name, "on_") && !hooks[name] {
			return nil, fmt.Errorf("card %s: unknown hook %q", card.ID, name)
		}
	}
	if card.Semblance != nil {
		switch {
		case defs["semblance"]:
			// One source of truth: the script owns the semblance, the YAML
			// fields must be absent.
			if hasYAMLFields(card.Semblance) {
				return nil, fmt.Errorf("card %s: semblance has a script, so the fields power, heal, stun and effects must be absent", card.ID)
			}
		default:
			if !hasYAMLFields(card.Semblance) {
				return nil, fmt.Errorf("card %s: semblance has no script and none of power, heal, stun or effects", card.ID)
			}
		}
	}
	for _, atk := range card.Attacks {
		if atk.Script != "" && !defs[atk.Script] {
			return nil, fmt.Errorf("card %s: attack %q uses script %q which the script does not define", card.ID, atk.ID, atk.Script)
		}
	}

	state := make(map[string]starlark.Value, len(card.State))
	for name, def := range card.State {
		value, err := stateDefault(name, def)
		if err != nil {
			return nil, fmt.Errorf("card %s: %w", card.ID, err)
		}
		state[name] = value
	}

	return &cardScript{program: program, state: state}, nil
}

// hasYAMLFields reports whether a semblance sets any of the fields that
// resolve without a script.
func hasYAMLFields(sb *cards.Semblance) bool {
	return sb.Power != 0 || sb.Heal != 0 || sb.Stun != 0 || len(sb.Effects) > 0
}

// stateDefault converts one YAML state default to its starlark value.
func stateDefault(name string, def any) (starlark.Value, error) {
	switch v := def.(type) {
	case int:
		return starlark.MakeInt(v), nil
	case float64:
		return starlark.Float(v), nil
	case bool:
		return starlark.Bool(v), nil
	case string:
		return starlark.String(v), nil
	default:
		return nil, fmt.Errorf("state %q: default value must be an int, float, bool or string, got %T", name, def)
	}
}
