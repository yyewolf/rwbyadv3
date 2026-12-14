package duel

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"

	"go.starlark.net/starlark"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

// Fighter is a card definition plus its computed stats. A fighter built by
// Library.Fighter also carries its card's compiled script and state defaults.
type Fighter struct {
	Card  *cards.Card
	Stats cards.Stats

	program       *starlark.Program         // nil for cards without a script
	stateDefaults map[string]starlark.Value // declared per-fight state, typed by default value
}

// NewFighter builds a fighter without a script. Library.Fighter attaches a
// card's compiled script and state defaults.
func NewFighter(card *cards.Card, stats cards.Stats) Fighter {
	return Fighter{Card: card, Stats: stats}
}

// Choice is what a player picks for one turn: an attack by id, or the semblance.
type Choice struct {
	Attack    string
	Semblance bool
}

// EndReason says why a fight stopped.
type EndReason int

const (
	EndNone EndReason = iota
	EndKnockout
	EndTurnCap
	EndScriptError
)

// Result is the outcome of a finished fight. Winner is 0, 1, or -1 for a draw.
type Result struct {
	Winner int
	Reason EndReason
	Turns  int
}

// StatusView is a read-only look at one active status. Stun is not listed:
// it is applied straight to the fighter's state, like an attack stun.
type StatusView struct {
	Name     string
	Strength int
	Turns    int
	Stat     string
}

// FighterView is a read-only look at one fighter's state.
type FighterView struct {
	Health    int
	MaxHealth int
	Aura      int
	MaxAura   int
	Stats     cards.Stats
	Statuses  []StatusView
	Resources map[string]int // script-defined counters; nil when none is set
}

type fighterState struct {
	fighter   Fighter
	maxHealth int
	maxAura   int
	health    int
	aura      int

	cooldownUntil map[string]int // attack id -> last turn it is unusable
	statuses      []activeStatus // active statuses; stun is not stored here
	stunned       bool           // the fighter's next action is replaced by a stunned event
	stunProtected bool           // the fighter's last action was lost to a stun
	stunLostTurn  int            // the turn that action was lost
	onDeathFired  bool           // on_death ran once when this fighter reached 0 health
	resources     map[string]int // script-defined counters (combo points and the like), never below 0
}

// Fight runs one 1v1 duel. Same seed and same choices give identical events.
type Fight struct {
	rules    Rules
	fighters [2]fighterState
	turn     int
	rng      *rand.Rand

	ended  bool
	winner int
	reason EndReason

	pending []Event

	// history is what each side played, in order, for policies.
	history [2][]Choice

	// boost is the clash bonus in percent while the clash winner's own
	// action runs, -1 otherwise; boostSide is the winner it belongs to.
	boost     int
	boostSide Side

	// Script state: each fight runs its fighters' program top levels in
	// fresh threads, so fights never share globals or state.
	globals      [2]starlark.StringDict
	scriptStates [2]*scriptState
	scriptErr    *ScriptError // the first script error, if any
}

// New starts a fight between two fighters. Cards are expected to be validated
// at load time (cards.Validate), which also guarantees every card has a free
// attack so Choices is never empty; New re-checks the invariants it relies on.
func New(a, b Fighter, seed uint64, rules Rules) (*Fight, error) {
	for i, f := range [2]Fighter{a, b} {
		if f.Card == nil {
			return nil, fmt.Errorf("fighter %d has no card", i)
		}
		if f.Stats.Health <= 0 {
			return nil, fmt.Errorf("fighter %d (%s): health must be greater than 0", i, f.Card.ID)
		}
		if len(f.Card.Attacks) == 0 {
			return nil, fmt.Errorf("fighter %d (%s): card has no attacks", i, f.Card.ID)
		}
		hasFree := false
		for _, atk := range f.Card.Attacks {
			if atk.AuraCost == 0 && atk.Cooldown == 0 {
				hasFree = true
				break
			}
		}
		if !hasFree {
			return nil, fmt.Errorf("fighter %d (%s): needs at least one free attack", i, f.Card.ID)
		}
	}

	f := &Fight{
		rules: rules,
		rng:   rand.New(rand.NewPCG(seed, seed)),
		boost: -1,
	}
	for i, fighter := range [2]Fighter{a, b} {
		f.fighters[i] = fighterState{
			fighter:       fighter,
			maxHealth:     fighter.Stats.Health,
			maxAura:       fighter.Stats.Aura,
			health:        fighter.Stats.Health,
			aura:          fighter.Stats.Aura,
			cooldownUntil: make(map[string]int),
		}
		f.scriptStates[i] = newScriptState(fighter.stateDefaults)
		if fighter.program != nil {
			globals, err := initScriptGlobals(fighter)
			if err != nil {
				return nil, fmt.Errorf("fighter %d (%s): %w", i, fighter.Card.ID, err)
			}
			f.globals[i] = globals
		}
	}
	return f, nil
}

// stats returns a fighter's effective stats: the base stats with buff and
// debuff statuses applied per stat.
func (f *Fight) stats(s Side) cards.Stats {
	out := f.fighters[s].fighter.Stats
	out.Damage = applyStatPct(out.Damage, f.statusStatMod(s, "damage"))
	out.Armor = applyStatPct(out.Armor, f.statusStatMod(s, "armor"))
	out.Speed = applyStatPct(out.Speed, f.statusStatMod(s, "speed"))
	out.Healing = applyStatPct(out.Healing, f.statusStatMod(s, "healing"))
	return out
}

func (f *Fight) emit(ev Event) {
	ev.Turn = f.turn
	f.pending = append(f.pending, ev)
}

// Choices lists the legal choices for a side for the upcoming turn: attacks
// off cooldown and affordable, then the semblance if it has one and is
// affordable. Stun is not a choice concern; Resolve replaces the action.
func (f *Fight) Choices(s Side) []Choice {
	return f.legalChoices(s, f.turn+1)
}

func (f *Fight) legalChoices(s Side, turn int) []Choice {
	st := &f.fighters[s]
	var out []Choice
	for _, atk := range st.fighter.Card.Attacks {
		if f.attackUsable(s, atk, turn) {
			out = append(out, Choice{Attack: atk.ID})
		}
	}
	if sb := st.fighter.Card.Semblance; sb != nil && sb.AuraCost <= st.aura {
		out = append(out, Choice{Semblance: true})
	}
	return out
}

func (f *Fight) attackUsable(s Side, atk cards.Attack, turn int) bool {
	st := &f.fighters[s]
	if atk.AuraCost > st.aura {
		return false
	}
	if until, ok := st.cooldownUntil[atk.ID]; ok && turn <= until {
		return false
	}
	return true
}

func findAttack(card *cards.Card, id string) (cards.Attack, bool) {
	for _, atk := range card.Attacks {
		if atk.ID == id {
			return atk, true
		}
	}
	return cards.Attack{}, false
}

func (f *Fight) validateChoice(s Side, c Choice, turn int) error {
	st := &f.fighters[s]
	if c.Semblance {
		sb := st.fighter.Card.Semblance
		if sb == nil {
			return fmt.Errorf("card %s has no semblance", st.fighter.Card.ID)
		}
		if sb.AuraCost > st.aura {
			return fmt.Errorf("not enough aura for the semblance: need %d, have %d", sb.AuraCost, st.aura)
		}
		return nil
	}
	atk, ok := findAttack(st.fighter.Card, c.Attack)
	if !ok {
		return fmt.Errorf("unknown attack %q", c.Attack)
	}
	if until, ok := st.cooldownUntil[atk.ID]; ok && turn <= until {
		return fmt.Errorf("attack %q is on cooldown", atk.ID)
	}
	if atk.AuraCost > st.aura {
		return fmt.Errorf("not enough aura for %q: need %d, have %d", atk.ID, atk.AuraCost, st.aura)
	}
	return nil
}

// Resolve plays one turn from both choices and returns the ordered events.
// It validates both choices before touching any state, so a rejected Resolve
// leaves the fight unchanged.
func (f *Fight) Resolve(a, b Choice) ([]Event, error) {
	if f.ended {
		return nil, errors.New("duel: the fight is over")
	}
	choices := [2]Choice{a, b}
	for s := Side(0); s <= 1; s++ {
		if err := f.validateChoice(s, choices[s], f.turn+1); err != nil {
			return nil, fmt.Errorf("side %d: %w", s, err)
		}
	}

	for s := Side(0); s <= 1; s++ {
		f.history[s] = append(f.history[s], choices[s])
	}

	f.turn++
	f.emit(Event{Kind: EventTurn})

	f.turnStart()
	if !f.ended {
		winner := f.clashOf(a, b)
		if winner >= 0 {
			f.announceClash(winner, choices)
		}
		f.act(f.orderOf(a, b, winner), choices, winner)
	}
	f.turnEnd()

	events := f.pending
	f.pending = nil
	if f.scriptErr != nil {
		return events, f.scriptErr
	}
	return events, nil
}

// turnStart runs everything that happens before the actions: each fighter's
// script may act first, then aura regen, then burn.
func (f *Fight) turnStart() {
	// Turn start: each fighter's script may act before anything else.
	for s := Side(0); s <= 1; s++ {
		f.callHook(s, "on_turn_start", nil, 0)
		if f.scriptErr != nil {
			break
		}
	}

	// Turn start: each fighter regains part of their max aura.
	if f.scriptErr == nil {
		for s := Side(0); s <= 1; s++ {
			if gain := f.fighters[s].maxAura * f.rules.AuraRegenPct / 100; gain > 0 {
				f.changeAura(s, gain, "regen", "")
			}
		}
	}

	// Turn start: burn ticks on every fighter. Both burning out in the same
	// tick is a draw, so the knockout check runs after every tick.
	if f.scriptErr == nil {
		for s := Side(0); s <= 1; s++ {
			f.tickBurn(s)
			if f.scriptErr != nil {
				break
			}
		}
		f.checkKnockout()
	}
}

// clashOf returns the side whose attack type beats the other's, or -1 when
// the choices do not clash. A semblance never clashes.
func (f *Fight) clashOf(a, b Choice) int {
	choices := [2]Choice{a, b}
	var types [2]string
	for s := Side(0); s <= 1; s++ {
		types[s] = cards.ClashNone
		if choices[s].Semblance {
			continue
		}
		if atk, ok := findAttack(f.fighters[s].fighter.Card, choices[s].Attack); ok {
			types[s] = ClashType(&atk)
		}
	}
	return f.rules.Clash.Winner(types[0], types[1])
}

// announceClash emits the clash event and lets both scripts react to it.
func (f *Fight) announceClash(winner int, choices [2]Choice) {
	w := Side(winner)
	f.emit(Event{Kind: EventClash, Actor: w, Target: other(w), Attack: choiceID(choices[w]), Text: choiceID(choices[other(w)])})
	for s := Side(0); s <= 1; s++ {
		f.callHookWon(s, "on_clash", s == w)
	}
}

// orderOf is the order the sides act in: the clash winner first with first
// strike, else attack (or semblance) speed plus fighter speed, highest first,
// ties broken by the seeded generator.
func (f *Fight) orderOf(a, b Choice, winner int) [2]Side {
	if winner >= 0 && f.rules.Clash.FirstStrike {
		return [2]Side{Side(winner), other(Side(winner))}
	}
	order := [2]Side{0, 1}
	pa, pb := f.priority(0, a), f.priority(1, b)
	switch {
	case pb > pa:
		order = [2]Side{1, 0}
	case pa == pb:
		if f.rng.IntN(2) == 1 {
			order = [2]Side{1, 0}
		}
	}
	return order
}

// act plays both sides' actions in order. The clash winner's action runs
// with the clash bonus on; a winner knocked out or stunned first gets none.
func (f *Fight) act(order [2]Side, choices [2]Choice, winner int) {
	for _, s := range order {
		if f.ended {
			break
		}
		st := &f.fighters[s]
		if st.health <= 0 {
			continue // knocked out before this action resolves
		}
		f.tickBleed(s) // bleed ticks whenever this fighter would act, stunned or not
		f.checkKnockout()
		if f.ended {
			break // the bleed knocked its owner out
		}
		if st.stunned {
			st.stunned = false
			st.stunProtected = true
			st.stunLostTurn = f.turn
			f.emit(Event{Kind: EventStunned, Actor: s})
			continue
		}
		if winner >= 0 && s == Side(winner) {
			f.boost, f.boostSide = f.rules.Clash.BonusPct, s
		}
		f.performAction(s, choices[s])
		f.boost = -1
		f.checkKnockout()
	}
}

// turnEnd counts every active status down, the ones at 0 expire, and ends a
// fight that reached the turn cap.
func (f *Fight) turnEnd() {
	if !f.ended {
		f.tickStatuses()
	}

	if !f.ended && f.turn >= f.rules.TurnCap {
		share := func(s Side) int { return f.fighters[s].health * 1000 / f.fighters[s].maxHealth }
		winner := -1
		switch sa, sb := share(0), share(1); {
		case sa > sb:
			winner = 0
		case sb > sa:
			winner = 1
		}
		f.end(EndTurnCap, winner)
	}
}

// Cooldown is how many upcoming turns an attack stays unusable for side s,
// 0 when it is off cooldown.
func (f *Fight) Cooldown(s Side, attackID string) int {
	if until, ok := f.fighters[s].cooldownUntil[attackID]; ok && until > f.turn {
		return until - f.turn
	}
	return 0
}

// History lists the choices side s played, in order.
func (f *Fight) History(s Side) []Choice {
	return slices.Clone(f.history[s])
}

func (f *Fight) priority(s Side, c Choice) int {
	st := &f.fighters[s]
	speed := f.stats(s).Speed
	if c.Semblance {
		return st.fighter.Card.Semblance.Speed + speed
	}
	if atk, ok := findAttack(st.fighter.Card, c.Attack); ok {
		return atk.Speed + speed
	}
	return speed
}

// performAction plays one side's action. The choice was validated at Resolve
// entry, but the other fighter's action may have drained this fighter's aura
// since; in that case the choice is swapped for the first legal one and the
// swap is logged (the validated free attack always exists and is always
// affordable).
func (f *Fight) performAction(s Side, c Choice) {
	st := &f.fighters[s]

	if !f.choiceAffordable(s, c) {
		fallback, ok := f.firstLegal(s)
		if !ok {
			return // cannot happen: validation guarantees a free attack
		}
		f.emit(Event{
			Kind:   EventLog,
			Actor:  s,
			Attack: choiceID(c),
			Text:   fmt.Sprintf("not enough aura for %s, used %s instead", choiceID(c), choiceID(fallback)),
		})
		c = fallback
	}

	if c.Semblance {
		sb := st.fighter.Card.Semblance
		f.emit(Event{Kind: EventAction, Actor: s, Attack: "semblance", Source: "semblance"})
		if sb.AuraCost > 0 {
			f.changeAura(s, -sb.AuraCost, "cost", "semblance")
		}
		// Without a script the semblance resolves exactly like an attack
		// with its YAML fields; the hook is a no-op when none is defined.
		f.resolveStrike(s, "semblance", "semblance", strike{
			Power:   sb.Power,
			Stun:    sb.Stun,
			Heal:    sb.Heal,
			Effects: sb.Effects,
		})
		f.callHook(s, "semblance", nil, 0)
		return
	}

	atk, ok := findAttack(st.fighter.Card, c.Attack)
	if !ok {
		return // cannot happen: the fallback is always a known attack
	}

	f.emit(Event{Kind: EventAction, Actor: s, Attack: atk.ID, Source: "attack"})
	if atk.AuraCost > 0 {
		f.changeAura(s, -atk.AuraCost, "cost", atk.ID)
	}

	f.resolveStrike(s, atk.ID, "attack", strike{
		Power:    atk.Power,
		Stun:     atk.Stun,
		Heal:     atk.Heal,
		AuraGain: atk.AuraGain,
		Effects:  atk.Effects,
	})

	if atk.Cooldown > 0 {
		st.cooldownUntil[atk.ID] = f.turn + atk.Cooldown
	}

	// The attack's script runs after its YAML resolution, dodged or not.
	if atk.Script != "" {
		f.callHook(s, atk.Script, nil, 0)
	}
}

// strike is the YAML part of one offensive action, shared by attacks and
// semblances without a script.
type strike struct {
	Power    int
	Stun     int
	Heal     int
	AuraGain int
	Effects  []cards.Effect
}

// resolveStrike plays the shared YAML resolution of an attack or a
// YAML-only semblance, in the order: dodge roll, damage, stun, heal, aura
// gain, effects. id and source name the action in the events.
func (f *Fight) resolveStrike(s Side, id, source string, st strike) {
	def := other(s)
	dodged := false
	if st.Power > 0 {
		chance := f.rules.DodgeBase + f.rules.DodgePerSpeed*(f.stats(def).Speed-f.stats(s).Speed)
		chance = min(max(chance, 0), f.rules.DodgeCap)
		if chance > 0 && f.rng.IntN(100) < chance {
			dodged = true
			f.emit(Event{Kind: EventDodge, Actor: def, Target: s, Attack: id, Source: source})
		}
	}

	if !dodged {
		if st.Power > 0 {
			raw := st.Power * f.stats(s).Damage / 100
			f.applyDamage(s, def, raw, damageOpts{Source: source, Attack: id}, 0)
		}
		if st.Stun > 0 && f.canStun(def) && f.rng.IntN(100) < st.Stun {
			f.fighters[def].stunned = true
		}
		if heal := st.Heal * f.stats(s).Healing / 100; heal > 0 {
			f.heal(s, heal, source, id)
		}
		if st.AuraGain > 0 {
			f.changeAura(s, st.AuraGain, "gain", id)
		}
	}

	// YAML effects apply after the hit. A dodge skips the effects aimed at
	// the defender; the attacker's own effects still land.
	for _, e := range st.Effects {
		target := s
		if e.Target == "foe" {
			if dodged {
				continue
			}
			target = def
		}
		f.applyStatusFull(target, e.Status, e.Stat, e.Strength, e.Turns)
	}
}

func (f *Fight) firstLegal(s Side) (Choice, bool) {
	choices := f.legalChoices(s, f.turn)
	if len(choices) == 0 {
		return Choice{}, false
	}
	return choices[0], true
}

// canStun reports whether a stun roll may be made against s: a fighter whose
// last action was lost to a stun cannot be stunned again that turn or the next.
func (f *Fight) canStun(s Side) bool {
	st := &f.fighters[s]
	if !st.stunProtected {
		return true
	}
	return f.turn > st.stunLostTurn+1
}

// changeAura moves a fighter's aura by delta, capped at 0 and max, and emits an
// aura event with the applied delta.
func (f *Fight) changeAura(s Side, delta int, source, attack string) {
	st := &f.fighters[s]
	before := st.aura
	st.aura = min(max(st.aura+delta, 0), st.maxAura)
	if applied := st.aura - before; applied != 0 {
		f.emit(Event{Kind: EventAura, Target: s, Actor: s, Attack: attack, Source: source, Amount: applied})
	}
}

// heal raises a fighter's health, capped at max, and emits a heal event.
func (f *Fight) heal(s Side, amount int, source, attack string) {
	st := &f.fighters[s]
	before := st.health
	st.health = min(st.health+amount, st.maxHealth)
	if gained := st.health - before; gained > 0 {
		f.emit(Event{Kind: EventHeal, Actor: s, Target: s, Attack: attack, Source: source, Amount: gained})
	}
}

// choiceID names a choice in events: the attack id, or "semblance".
func choiceID(c Choice) string {
	if c.Semblance {
		return "semblance"
	}
	return c.Attack
}

// choiceAffordable reports whether the chosen action can still be paid for.
// Cooldowns cannot change between validation and the action, so only the
// fighter's current Aura matters here.
func (f *Fight) choiceAffordable(s Side, c Choice) bool {
	st := &f.fighters[s]
	if c.Semblance {
		sb := st.fighter.Card.Semblance
		return sb != nil && sb.AuraCost <= st.aura
	}
	atk, ok := findAttack(st.fighter.Card, c.Attack)
	return ok && atk.AuraCost <= st.aura
}

// checkKnockout ends the fight when a fighter is at 0 health, the survivor
// winning. If both went down during the same action — a scripted recoil or a
// shared damage effect — the fight is a draw and every fallen fighter gets a
// knockout event.
func (f *Fight) checkKnockout() {
	if f.ended {
		return
	}
	down := [2]bool{
		f.fighters[0].health <= 0,
		f.fighters[1].health <= 0,
	}
	if !down[0] && !down[1] {
		return
	}
	if down[0] {
		f.emit(Event{Kind: EventKnockout, Actor: SideB, Target: SideA})
	}
	if down[1] {
		f.emit(Event{Kind: EventKnockout, Actor: SideA, Target: SideB})
	}
	winner := -1
	switch {
	case down[0] && !down[1]:
		winner = 1
	case down[1] && !down[0]:
		winner = 0
	}
	f.end(EndKnockout, winner)
}

func (f *Fight) end(reason EndReason, winner int) {
	f.ended = true
	f.reason = reason
	f.winner = winner
	f.emit(Event{Kind: EventEnd})
}

// Result returns the fight outcome once it is over.
func (f *Fight) Result() (Result, bool) {
	if !f.ended {
		return Result{}, false
	}
	return Result{Winner: f.winner, Reason: f.reason, Turns: f.turn}, true
}

// Snapshot returns a read-only view of one fighter's state.
// ClashBonusPct is the damage bonus of a clash winner under the fight's rules.
func (f *Fight) ClashBonusPct() int { return f.rules.Clash.BonusPct }

func (f *Fight) Snapshot(s Side) FighterView {
	st := &f.fighters[s]
	var statuses []StatusView
	if len(st.statuses) > 0 {
		statuses = make([]StatusView, len(st.statuses))
		for i, status := range st.statuses {
			statuses[i] = StatusView{Name: status.Name, Strength: status.Strength, Turns: status.Turns, Stat: status.Stat}
		}
	}
	var resources map[string]int
	if len(st.resources) > 0 {
		resources = maps.Clone(st.resources)
	}
	return FighterView{
		Health:    st.health,
		MaxHealth: st.maxHealth,
		Aura:      st.aura,
		MaxAura:   st.maxAura,
		Stats:     f.stats(s),
		Statuses:  statuses,
		Resources: resources,
	}
}
