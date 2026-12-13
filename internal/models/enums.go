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
	LootBoxLimited LootBoxType = "limited"
)

func LootBoxTypes() []LootBoxType {
	return []LootBoxType{LootBoxClassic, LootBoxRare, LootBoxSpecial, LootBoxLimited}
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

// PveResult says how a PvE fight ended.
type PveResult string

const (
	PveResultWin     PveResult = "win"
	PveResultLoss    PveResult = "loss"
	PveResultDraw    PveResult = "draw"
	PveResultFled    PveResult = "fled"
	PveResultTimeout PveResult = "timeout"
)
