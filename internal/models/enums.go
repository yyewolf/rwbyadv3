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
