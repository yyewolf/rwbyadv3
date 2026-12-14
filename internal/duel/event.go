package duel

// Side is one of the two fighters in a duel: 0 or 1.
type Side int

const (
	SideA Side = 0
	SideB Side = 1
)

// other returns the opposing side.
func other(s Side) Side { return 1 - s }

// EventKind classifies an event emitted while resolving a turn.
type EventKind string

const (
	EventTurn     EventKind = "turn"
	EventClash    EventKind = "clash"
	EventAction   EventKind = "action"
	EventStunned  EventKind = "stunned"
	EventDodge    EventKind = "dodge"
	EventDamage   EventKind = "damage"
	EventHeal     EventKind = "heal"
	EventAura     EventKind = "aura"
	EventStatus   EventKind = "status"
	EventExpire   EventKind = "expire"
	EventLog      EventKind = "log"
	EventKnockout EventKind = "knockout"
	EventEnd      EventKind = "end"
)

// Event is one thing that happened during a fight. Discord and the simulator
// render these in order.
type Event struct {
	Turn   int
	Kind   EventKind
	Actor  Side // the side that did the thing (the dodger, the stunned fighter, the winner of a knockout or a clash)
	Target Side // the side the thing happened to (the defender, the fighter whose aura changed)

	Attack string // attack id, or "semblance"
	Status string // status name for status/expire events
	Source string // "attack", "semblance", "regen", "cost", "gain", "burn", "bleed", "script"
	Text   string // free text for log events; the loser's choice id for clash events

	Amount       int // total damage (AuraDamage+HealthDamage), or the heal/aura delta
	AuraDamage   int
	HealthDamage int
}
