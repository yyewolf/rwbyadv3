package live

import "math"

// Dungeon run tuning. The numbers the run's feel lives on: how much health
// the Grimm get from their cards, how hard they hit, what a cleared room
// heals, the spike rhythm and each behaviour's speeds and wind-ups.
// TestDungeonBalance shows what a change does to win rates and fight lengths.
const (
	enemyHPScale     = 2.5  // a Grimm's health, as a multiple of its card's
	bossHPScale      = 12.0 // the boss room's Grimm, a much bigger share
	enemyDamageScale = 0.38 // a Grimm's damage, as a multiple of its card's
	clearHeal        = 0.15 // of max health, healed when a room clears
	spikePeriod      = 2.0  // seconds per spike cycle
	spikeUp          = 0.7  // seconds the spikes are up each cycle
	spikeDamage      = 0.12 // of the actor's max health, once per rise

	enemyWake  = 0.6 // seconds a spawned Grimm waits before acting
	runIV      = 50.0
	runRarity  = 1
	bossRarity = 2

	beastSpeed     = 110.0
	beastRange     = 90.0 // within this it winds up its lunge
	beastArc       = 70.0 * math.Pi / 180
	beastWindup    = 0.5
	beastLungeTime = 0.2
	beastLungeDist = 120.0

	flyerSpeed      = 130.0
	flyerNear       = 220.0 // it keeps this much distance…
	flyerFar        = 320.0 // …but not more than this
	flyerEvery      = 2.2   // seconds between its shots
	flyerWindup     = 0.6
	flyerProjSpeed  = 260.0
	flyerDmgMult    = 0.8 // the shot's damage, as a multiple of its card's
	flyerShotW      = 40.0
	hostileProjLife = 4.0 // long enough to cross a room

	giantSpeed  = 60.0
	giantRange  = 120.0 // within this it winds up its slam
	giantWindup = 0.8
	giantSlamR  = 110.0

	leapTime   = 0.25 // seconds a leaping Grimm is in the air
	maxSpawned = 2    // Creeps one Grimm may have called at a time

	poiseLimit    = 60.0 // the stun a Grimm takes before it staggers
	giantPoise    = 1.8
	elitePoise    = 1.5
	poiseDecay    = 12.0 // per second
	reelTime      = 0.7  // seconds a staggered Grimm stands still
	steadyTime    = 2.5  // seconds it cannot be staggered again after
	semblanceStun = 1000.0

	// What the Grimm gain as the card's level goes from threatFrom to threatTo.
	threatFrom   = 10
	threatTo     = 60
	threatCurve  = 0.7
	threatDamage = 5.6
	threatHP     = 0.3

	eliteHP     = 1.7
	eliteDamage = 1.25
	eliteSize   = 1.2
	eliteHaste  = 0.7 // of its signature's pause
	eliteLevel  = 15  // no elites, no boss pack below this card level

	ragePack = 2 // Creeps a boss calls at half health

	lootSeed      = 0x5eed // mixed into a room's seed before drawing its loot
	pickupRadius  = 20.0   // how far a pickup reaches, past the player's circle
	rareBoxChance = 0.1    // a secret room's chance of a rare box
)
