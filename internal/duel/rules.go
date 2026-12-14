package duel

// Rules holds every tunable combat constant, so the simulator can change them.
type Rules struct {
	AuraRegenPct  int // percentage of max aura regained at each turn start
	DodgeBase     int // base dodge chance in percent
	DodgePerSpeed int // added dodge percent per point of speed advantage
	DodgeCap      int // maximum dodge chance in percent
	TurnCap       int // fight ends with EndTurnCap after this many turns
	StepLimit     uint64
	HookDepth     int
	Clash         ClashRules
}

// DefaultRules returns the starting values for the rules. The simulator tunes them.
func DefaultRules() Rules {
	return Rules{
		AuraRegenPct:  5,
		DodgeBase:     5,
		DodgePerSpeed: 2,
		DodgeCap:      30,
		TurnCap:       50,
		StepLimit:     100_000,
		HookDepth:     3,
		Clash: ClashRules{
			Beats:       map[string][]string{"dash": {"ranged"}, "ranged": {"melee"}, "melee": {"dash"}},
			BonusPct:    10,
			FirstStrike: false,
		},
	}
}
