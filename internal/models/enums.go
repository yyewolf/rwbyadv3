package models

// MaxDungeons is how many dungeons a player gets back at every reset.
const MaxDungeons = 3

type AuthStateType string

const (
	DiscordLogin    AuthStateType = "discord_login"
	GithubCheckStar AuthStateType = "discord_check_star"
)

type LootBoxType string

const (
	LootBoxClassic LootBoxType = "classic"
	LootBoxRare    LootBoxType = "rare"
	LootBoxSpecial LootBoxType = "special"
)

// LootBoxTypes lists every box tier, in the order /open shows them. A set
// box is a special box with a set id, and a card box a special one with a
// card type; both share the special tier.
func LootBoxTypes() []LootBoxType {
	return []LootBoxType{
		LootBoxClassic,
		LootBoxRare,
		LootBoxSpecial,
	}
}

// Label is the user-facing name of a box type: the /open buttons and the
// shop replies.
func (t LootBoxType) Label() string {
	return string(t)
}

// PveKind says who a PvE fight is for.
type PveKind string

const (
	PveKindSolo  PveKind = "solo"
	PveKindArena PveKind = "arena"
)

// PveStatus is where a PvE fight is in its life.
type PveStatus string

const (
	PveActive   PveStatus = "active"
	PveFinished PveStatus = "finished"
)

// ArenaStatus is where an arena is in its life.
type ArenaStatus string

const (
	ArenaActive ArenaStatus = "active"
	ArenaWon    ArenaStatus = "won"
	ArenaLost   ArenaStatus = "lost"
)

// DungeonStatus is where a dungeon run is in its life.
type DungeonStatus string

const (
	DungeonActive DungeonStatus = "active"
	DungeonWon    DungeonStatus = "won"
	DungeonLost   DungeonStatus = "lost"
)

// PveResult says how a PvE fight ended.
type PveResult string

const (
	PveResultWin     PveResult = "win"
	PveResultLoss    PveResult = "loss"
	PveResultDraw    PveResult = "draw"
	PveResultFled    PveResult = "fled"
	PveResultTimeout PveResult = "timeout"
)

// TradeStatus is where a trade offer is in its life.
type TradeStatus string

const (
	TradePending   TradeStatus = "pending"
	TradeAccepted  TradeStatus = "accepted"
	TradeDeclined  TradeStatus = "declined"
	TradeCancelled TradeStatus = "cancelled"
	TradeExpired   TradeStatus = "expired"
	TradeCountered TradeStatus = "countered"
	TradeFailed    TradeStatus = "failed"
)

// UpgradeStatus is where a card upgrade session is in its life: open while
// the player can still push, then banked (EV applied) or missed (EV lost).
type UpgradeStatus string

const (
	UpgradeOpen   UpgradeStatus = "open"
	UpgradeBanked UpgradeStatus = "banked"
	UpgradeMissed UpgradeStatus = "missed"
)
