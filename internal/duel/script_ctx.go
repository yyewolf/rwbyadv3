package duel

import (
	"fmt"

	"go.starlark.net/starlark"
)

// fighterViewValue is the read-only script view of one fighter, built from
// the fight's Snapshot at hook-call time.
type fighterViewValue struct {
	side Side
	view FighterView
}

func (v *fighterViewValue) String() string {
	return fmt.Sprintf("<fighter side %d: %d/%d health, %d/%d aura>",
		v.side, v.view.Health, v.view.MaxHealth, v.view.Aura, v.view.MaxAura)
}
func (v *fighterViewValue) Type() string         { return "fighter_view" }
func (v *fighterViewValue) Freeze()              {}
func (v *fighterViewValue) Truth() starlark.Bool { return starlark.True }
func (v *fighterViewValue) Hash() (uint32, error) {
	return 0, fmt.Errorf("unhashable type: %s", v.Type())
}

func (v *fighterViewValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "side":
		return starlark.MakeInt(int(v.side)), nil
	case "health":
		return starlark.MakeInt(v.view.Health), nil
	case "max_health":
		return starlark.MakeInt(v.view.MaxHealth), nil
	case "aura":
		return starlark.MakeInt(v.view.Aura), nil
	case "max_aura":
		return starlark.MakeInt(v.view.MaxAura), nil
	case "damage":
		return starlark.MakeInt(v.view.Stats.Damage), nil
	case "armor":
		return starlark.MakeInt(v.view.Stats.Armor), nil
	case "speed":
		return starlark.MakeInt(v.view.Stats.Speed), nil
	case "healing":
		return starlark.MakeInt(v.view.Stats.Healing), nil
	case "statuses":
		statuses := make([]starlark.Value, 0, len(v.view.Statuses))
		for _, status := range v.view.Statuses {
			statuses = append(statuses, &statusViewValue{status: status})
		}
		return starlark.NewList(statuses), nil
	}
	return nil, nil
}

func (v *fighterViewValue) AttrNames() []string {
	return []string{"side", "health", "max_health", "aura", "max_aura", "damage", "armor", "speed", "healing", "statuses"}
}

// statusViewValue is the read-only script view of one active status.
type statusViewValue struct {
	status StatusView
}

func (v *statusViewValue) String() string {
	return fmt.Sprintf("<status %s strength %d turns %d>", v.status.Name, v.status.Strength, v.status.Turns)
}
func (v *statusViewValue) Type() string         { return "status_view" }
func (v *statusViewValue) Freeze()              {}
func (v *statusViewValue) Truth() starlark.Bool { return starlark.True }
func (v *statusViewValue) Hash() (uint32, error) {
	return 0, fmt.Errorf("unhashable type: %s", v.Type())
}

func (v *statusViewValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "name":
		return starlark.String(v.status.Name), nil
	case "strength":
		return starlark.MakeInt(v.status.Strength), nil
	case "turns":
		return starlark.MakeInt(v.status.Turns), nil
	case "stat":
		return starlark.String(v.status.Stat), nil
	}
	return nil, nil
}

func (v *statusViewValue) AttrNames() []string {
	return []string{"name", "strength", "turns", "stat"}
}

// hitValue is the hit object passed to before_hit, on_hit and on_damaged.
// Its amount is writable in before_hit and read-only everywhere else.
type hitValue struct {
	amount   int
	source   string
	attacker *fighterViewValue
	writable bool
}

// newHit builds the hit for one damage pipeline step. The source is the
// attack id for attack damage, and otherwise the damage source.
func newHit(src Side, opts damageOpts, amount int, view FighterView) *hitValue {
	source := opts.Source
	if opts.Source == "attack" {
		source = opts.Attack
	}
	return &hitValue{
		amount:   amount,
		source:   source,
		attacker: &fighterViewValue{side: src, view: view},
	}
}

func (h *hitValue) String() string {
	return fmt.Sprintf("<hit amount %d source %q>", h.amount, h.source)
}
func (h *hitValue) Type() string          { return "hit" }
func (h *hitValue) Freeze()               {}
func (h *hitValue) Truth() starlark.Bool  { return starlark.True }
func (h *hitValue) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable type: %s", h.Type()) }

func (h *hitValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "amount":
		return starlark.MakeInt(h.amount), nil
	case "source":
		return starlark.String(h.source), nil
	case "attacker":
		return h.attacker, nil
	}
	return nil, nil
}

func (h *hitValue) AttrNames() []string { return []string{"amount", "source", "attacker"} }

func (h *hitValue) SetField(name string, value starlark.Value) error {
	if name != "amount" {
		return fmt.Errorf("hit has no settable field %q", name)
	}
	if !h.writable {
		return fmt.Errorf("hit.amount is read-only in this hook")
	}
	i, ok := value.(starlark.Int)
	if !ok {
		return fmt.Errorf("hit.amount must be an int, got %s", value.Type())
	}
	amount, err := starlark.AsInt32(i)
	if err != nil {
		return fmt.Errorf("hit.amount: %w", err)
	}
	if amount < 0 {
		return fmt.Errorf("hit.amount must be at least 0, got %d", amount)
	}
	h.amount = amount
	return nil
}

// scriptCtx is the ctx object passed to every hook call.
type scriptCtx struct {
	f     *Fight
	side  Side
	hook  string
	depth int
	self  *fighterViewValue
	foe   *fighterViewValue
	state *scriptState
}

func (c *scriptCtx) String() string {
	return fmt.Sprintf("<ctx %s side %d turn %d>", c.hook, c.side, c.f.turn)
}
func (c *scriptCtx) Type() string          { return "ctx" }
func (c *scriptCtx) Freeze()               {}
func (c *scriptCtx) Truth() starlark.Bool  { return starlark.True }
func (c *scriptCtx) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable type: %s", c.Type()) }

func (c *scriptCtx) Attr(name string) (starlark.Value, error) {
	switch name {
	case "self":
		return c.self, nil
	case "foe":
		return c.foe, nil
	case "turn":
		return starlark.MakeInt(c.f.turn), nil
	case "state":
		return c.state, nil
	case "roll":
		return starlark.NewBuiltin("roll", c.roll), nil
	case "randint":
		return starlark.NewBuiltin("randint", c.randint), nil
	case "damage":
		return starlark.NewBuiltin("damage", c.damage), nil
	case "heal":
		return starlark.NewBuiltin("heal", c.heal), nil
	case "apply":
		return starlark.NewBuiltin("apply", c.apply), nil
	case "cleanse":
		return starlark.NewBuiltin("cleanse", c.cleanse), nil
	case "aura":
		return starlark.NewBuiltin("aura", c.aura), nil
	case "log":
		return starlark.NewBuiltin("log", c.log), nil
	case "resource":
		return starlark.NewBuiltin("resource", c.resource), nil
	case "add_resource":
		return starlark.NewBuiltin("add_resource", c.addResource), nil
	}
	return nil, nil
}

func (c *scriptCtx) AttrNames() []string {
	return []string{"self", "foe", "turn", "state", "roll", "randint", "damage", "heal", "apply", "cleanse", "aura", "log", "resource", "add_resource"}
}

// source names the origin of effects this hook requests: a semblance's own
// effects are semblance damage, every other hook's are script damage.
func (c *scriptCtx) source() string {
	if c.hook == "semblance" {
		return "semblance"
	}
	return "script"
}

// resolveTarget maps the target argument back to a side. Only the ctx's own
// view objects qualify.
func (c *scriptCtx) resolveTarget(target starlark.Value) (Side, error) {
	if target == starlark.Value(c.self) {
		return c.side, nil
	}
	if target == starlark.Value(c.foe) {
		return other(c.side), nil
	}
	return 0, fmt.Errorf("target must be ctx.self or ctx.foe")
}

func (c *scriptCtx) roll(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var pct int
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &pct); err != nil {
		return nil, err
	}
	return starlark.Bool(c.f.rng.IntN(100) < pct), nil
}

func (c *scriptCtx) randint(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var lo, hi int
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 2, &lo, &hi); err != nil {
		return nil, err
	}
	if lo > hi {
		return nil, fmt.Errorf("randint: lo %d is greater than hi %d", lo, hi)
	}
	return starlark.MakeInt(lo + c.f.rng.IntN(hi-lo+1)), nil
}

func (c *scriptCtx) damage(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var target starlark.Value
	var amount int
	var pierceAura, ignoreArmor bool
	if err := starlark.UnpackArgs(b.Name(), args, kwargs,
		"target", &target, "amount", &amount,
		"pierce_aura?", &pierceAura, "ignore_armor?", &ignoreArmor); err != nil {
		return nil, err
	}
	dst, err := c.resolveTarget(target)
	if err != nil {
		return nil, err
	}
	c.f.applyDamage(c.side, dst, amount, damageOpts{
		Source:      c.source(),
		IgnoreArmor: ignoreArmor,
		PierceAura:  pierceAura,
	}, c.depth+1)
	if c.f.scriptErr != nil {
		return nil, c.f.scriptErr
	}
	return starlark.None, nil
}

func (c *scriptCtx) heal(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var target starlark.Value
	var amount int
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "target", &target, "amount", &amount); err != nil {
		return nil, err
	}
	dst, err := c.resolveTarget(target)
	if err != nil {
		return nil, err
	}
	c.f.heal(dst, amount, c.source(), "")
	return starlark.None, nil
}

func (c *scriptCtx) apply(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var target starlark.Value
	var status, stat string
	var strength, turns int
	if err := starlark.UnpackArgs(b.Name(), args, kwargs,
		"target", &target, "status", &status, "strength", &strength, "turns", &turns,
		"stat?", &stat); err != nil {
		return nil, err
	}
	if !isKnownStatus(status) {
		return nil, fmt.Errorf("apply: unknown status %q", status)
	}
	if stat != "" {
		switch status {
		case "buff", "debuff":
			switch stat {
			case "damage", "armor", "speed", "healing":
			default:
				return nil, fmt.Errorf("apply: status %q requires a stat among damage, armor, speed, healing, got %q", status, stat)
			}
		default:
			return nil, fmt.Errorf("apply: status %q must not set a stat, got %q", status, stat)
		}
	}
	dst, err := c.resolveTarget(target)
	if err != nil {
		return nil, err
	}
	c.f.applyStatusFull(dst, status, stat, strength, turns)
	return starlark.None, nil
}

func (c *scriptCtx) cleanse(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var target starlark.Value
	var status string
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "target", &target, "status", &status); err != nil {
		return nil, err
	}
	dst, err := c.resolveTarget(target)
	if err != nil {
		return nil, err
	}
	c.f.cleanse(dst, status)
	return starlark.None, nil
}

func (c *scriptCtx) aura(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var target starlark.Value
	var delta int
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "target", &target, "delta", &delta); err != nil {
		return nil, err
	}
	dst, err := c.resolveTarget(target)
	if err != nil {
		return nil, err
	}
	c.f.changeAura(dst, delta, c.source(), "")
	return starlark.None, nil
}

func (c *scriptCtx) log(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var text starlark.String
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &text); err != nil {
		return nil, err
	}
	c.f.emit(Event{Kind: EventLog, Actor: c.side, Source: c.source(), Text: string(text)})
	return starlark.None, nil
}

func (c *scriptCtx) resource(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var name string
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &name); err != nil {
		return nil, err
	}
	return starlark.MakeInt(c.f.fighters[c.side].resources[name]), nil
}

// addResource changes one of the caller's counters by n; the result never
// goes below 0.
func (c *scriptCtx) addResource(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	var name string
	var n int
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 2, &name, &n); err != nil {
		return nil, err
	}
	st := &c.f.fighters[c.side]
	if st.resources == nil {
		st.resources = make(map[string]int)
	}
	st.resources[name] = max(st.resources[name]+n, 0)
	return starlark.None, nil
}
