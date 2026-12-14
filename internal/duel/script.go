package duel

import (
	"fmt"

	"go.starlark.net/starlark"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// rejectLoad is every script thread's Load: card scripts cannot load other
// modules.
func rejectLoad(_ *starlark.Thread, module string) (starlark.StringDict, error) {
	return nil, fmt.Errorf("load is not allowed in card scripts (module %q)", module)
}

// isKnownStatus reports whether status is one of the engine's statuses.
func isKnownStatus(status string) bool {
	for _, s := range cards.Statuses {
		if s == status {
			return true
		}
	}
	return false
}

// callHook invokes one hook function of the fighter on side s, if its card's
// script defines it. depth is the depth of the damage pipeline the hook
// belongs to (0 outside one); damage the hook requests goes back through
// applyDamage at depth+1. A Starlark error or an exceeded step limit ends the
// fight with a *ScriptError, retrievable from Resolve.
func (f *Fight) callHook(s Side, hook string, hit *hitValue, depth int) {
	f.invokeHook(s, hook, depth, func(ctx *scriptCtx) starlark.Tuple {
		if hit == nil {
			return starlark.Tuple{ctx}
		}
		hit.writable = hook == "before_hit"
		return starlark.Tuple{ctx, hit}
	})
}

// callHookWon invokes a hook that takes the outcome of a clash: (ctx, won).
func (f *Fight) callHookWon(s Side, hook string, won bool) {
	f.invokeHook(s, hook, 0, func(ctx *scriptCtx) starlark.Tuple {
		return starlark.Tuple{ctx, starlark.Bool(won)}
	})
}

// invokeHook builds the ctx for one hook call and calls the hook with the
// arguments args makes from it.
func (f *Fight) invokeHook(s Side, hook string, depth int, args func(*scriptCtx) starlark.Tuple) {
	if f.scriptErr != nil || f.ended {
		return
	}
	globals := f.globals[s]
	if globals == nil {
		return // the fighter's card has no script
	}
	fn, ok := globals[hook]
	if !ok {
		return // the hook is optional
	}

	cardID := f.fighters[s].fighter.Card.ID
	thread := &starlark.Thread{
		Name: fmt.Sprintf("%s:%s", cardID, hook),
		Load: rejectLoad,
	}
	thread.SetMaxExecutionSteps(f.rules.StepLimit)

	ctx := &scriptCtx{
		f:     f,
		side:  s,
		hook:  hook,
		depth: depth,
		self:  &fighterViewValue{side: s, view: f.Snapshot(s)},
		foe:   &fighterViewValue{side: other(s), view: f.Snapshot(other(s))},
		state: f.scriptStates[s],
	}

	if _, err := starlark.Call(thread, fn, args(ctx), nil); err != nil {
		f.failScript(s, hook, err)
	}
}

// failScript records the first script error, ends the fight with
// EndScriptError and winner -1, and adds the end event.
func (f *Fight) failScript(s Side, hook string, err error) {
	if f.scriptErr != nil {
		return // keep the root cause
	}
	f.scriptErr = &ScriptError{
		CardID: f.fighters[s].fighter.Card.ID,
		Hook:   hook,
		Turn:   f.turn,
		Err:    err,
	}
	f.end(EndScriptError, -1)
}

// initScriptGlobals runs one fighter's program top level in a fresh thread,
// returning the fight's own globals. Shared between fights: the same program
// may run concurrently, each Init creating fresh globals.
func initScriptGlobals(fighter Fighter) (starlark.StringDict, error) {
	thread := &starlark.Thread{
		Name: "fight:" + fighter.Card.ID,
		Load: rejectLoad,
	}
	globals, err := fighter.program.Init(thread, nil)
	if err != nil {
		return nil, err
	}
	globals.Freeze()
	return globals, nil
}
