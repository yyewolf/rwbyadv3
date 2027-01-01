// Package models holds the database entities, mapped with ant.
//
// The schema itself lives in migrations/*.sql and is applied by goose at
// startup. When a struct changes here, add a migration that matches it; the
// TestSchemaMatchesModels test fails until they agree.
package models

import (
	"time"
	"uuid"

	"github.com/skudra-go/ant"
)

type Player struct {
	ID        string // Discord user id
	CreatedAt time.Time
	UpdatedAt time.Time

	Username string

	Liens          int64
	LiensInAuction int64

	// Dust is the premium currency: the crystals that buff cards.
	Dust int64

	Level                     int64
	ExperiencePoints          int64
	ExperiencePointsThreshold int64

	BackpackLevel         int64
	BackpackReservedSlots int64

	// XPBoostUntil is when a bought XP boost stops working; nil means none.
	XPBoostUntil *time.Time

	// SuspendedUntil is when an admin's suspension ends: SuspendedForGood
	// when it does not, nil for a player who never was suspended.
	SuspendedUntil *time.Time

	SelectedCardID *uuid.UUID

	// FirstStepsHidden is set once the player hid the Activity Home's
	// getting started list, so it stays hidden on every device.
	FirstStepsHidden bool

	Limits       *PlayerLimit
	Cards        []Card
	Lootboxes    []LootBox
	SelectedCard *Card
	GithubStar   *GithubStar
	Daily        *Daily
	Auctions     []Auction
	Listings     []Listing
	Dungeons     []Dungeon
}

// NewPlayer is a player as /begin creates them.
func NewPlayer(id, username string) *Player {
	return &Player{
		ID:            id,
		Username:      username,
		Liens:         500,
		Level:         1,
		BackpackLevel: 1,
	}
}

func (Player) Configure(b *ant.ModelBuilder[Player]) {
	b.Table("players")
	b.HasOne(&Players.Limits).ForeignKey(&PlayerLimits.PlayerID)
	b.HasMany(&Players.Cards).ForeignKey(&Cards.PlayerID)
	b.HasMany(&Players.Lootboxes).ForeignKey(&LootBoxes.PlayerID)
	b.BelongsTo(&Players.SelectedCard).ForeignKey(&Players.SelectedCardID).OnDelete(ant.SetNull)
	b.HasOne(&Players.GithubStar).ForeignKey(&GithubStars.PlayerID)
	b.HasOne(&Players.Daily).ForeignKey(&Dailies.PlayerID)
	b.HasMany(&Players.Auctions).ForeignKey(&Auctions.PlayerID)
	b.HasMany(&Players.Listings).ForeignKey(&Listings.PlayerID)
	b.HasMany(&Players.Dungeons).ForeignKey(&Dungeons.PlayerID)
}

type PlayerLimit struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID           string `ant:"unique"`
	DungeonsLeft       int
	DungeonsResetAt    time.Time
	DuelsRewardedToday int
	GrimmRewardedToday int
	BoxDropsToday      int
	// ArenasRewardedToday and ChatXPRewardedToday count today's arena
	// payouts and paid chat messages, for their daily caps.
	ArenasRewardedToday int
	ChatXPRewardedToday int
}

func (PlayerLimit) Configure(b *ant.ModelBuilder[PlayerLimit]) {
	b.Table("player_limits")
}

// PlayerSetting holds which notifications a player wants. Created lazily: an
// absent row means every notification is on.
type PlayerSetting struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string `ant:"unique"`

	NotifyLevelUp     bool
	NotifyCardLevelUp bool
	NotifyMarket      bool
	NotifyTrades      bool
	NotifyMissions    bool
}

func (PlayerSetting) Configure(b *ant.ModelBuilder[PlayerSetting]) {
	b.Table("player_settings")
}

// DefaultPlayerSettings are the settings of a player with no row yet: every
// notification is on.
func DefaultPlayerSettings(playerID string) *PlayerSetting {
	return &PlayerSetting{
		PlayerID:          playerID,
		NotifyLevelUp:     true,
		NotifyCardLevelUp: true,
		NotifyMarket:      true,
		NotifyTrades:      true,
		NotifyMissions:    true,
	}
}

// GuildSetting holds a server's configuration, edited through /config. Created
// lazily: an absent row means the defaults (see DefaultGuildSetting).
type GuildSetting struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time

	GuildID string `ant:"unique"`

	// NotificationChannelID is the channel the bot posts guild-visible
	// announcements to. Nil means none was set.
	NotificationChannelID *string

	DuelsEnabled        bool
	MarketAnnouncements bool

	// ArenasEnabled turns server arenas on; LastArenaAt is the last time
	// one ran, for the spawn cooldown.
	ArenasEnabled bool
	LastArenaAt   *time.Time

	// BoxDropsEnabled lets chat messages in the server drop loot boxes.
	BoxDropsEnabled bool

	// HuntAnnouncements lets community hunts post in the announcement
	// channel: the vote, each team released and the last boss.
	HuntAnnouncements bool
}

func (GuildSetting) Configure(b *ant.ModelBuilder[GuildSetting]) {
	b.Table("guild_settings")
}

// DefaultGuildSetting is the configuration of a server with no row yet: duels
// arenas and box drops on, market announcements off, no channel.
func DefaultGuildSetting(guildID string) *GuildSetting {
	return &GuildSetting{
		GuildID:             guildID,
		DuelsEnabled:        true,
		MarketAnnouncements: false,
		ArenasEnabled:       true,
		BoxDropsEnabled:     true,
		HuntAnnouncements:   true,
	}
}

// ComebackGuild is what the bot knows of a server for the "we are back" post
// (internal/comeback). It names the server only, never who was seen there.
type ComebackGuild struct {
	GuildID string

	// PlayingSince is when someone was first seen using the bot there.
	PlayingSince *time.Time

	// PostedAt is set before the post is sent, so it never goes out twice.
	// Refused means the bot may not write in the channel.
	PostedAt  *time.Time
	Refused   bool
	ChannelID *string
	MessageID *string

	// LeftAt is when the bot was found gone from a server that got the post.
	LeftAt *time.Time
}

func (ComebackGuild) Configure(b *ant.ModelBuilder[ComebackGuild]) {
	b.Table("comeback_guilds")
	b.NoTimestamps()
	b.Key(&ComebackGuilds.GuildID)
}

type CardMetadata struct {
	Location string
}

// CardFavorite marks a player's favorite card. The pair (PlayerID, CardID) is
// the key: a card is favorited at most once, and deleting the card drops the
// row.
type CardFavorite struct {
	PlayerID string
	CardID   uuid.UUID

	Card *Card
}

func (CardFavorite) Configure(b *ant.ModelBuilder[CardFavorite]) {
	b.Table("player_card_favorites")
	b.NoTimestamps()
	b.CompositeKey(ant.F(&CardFavorites.PlayerID), ant.F(&CardFavorites.CardID))
	b.BelongsTo(&CardFavorites.Card).ForeignKey(&CardFavorites.CardID).OnDelete(ant.Cascade)
}

type Card struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID  string
	CardType  string
	Position  float64
	Available bool

	Level                     int64
	ExperiencePoints          int64
	ExperiencePointsThreshold int64

	Rarity int
	Buffs  int

	IndividualValue float64

	// EffortValue is the EV trained onto the card with /upgrade, stored as
	// integer hundredths ("centi-EV"): 0..EVCap, so 1500 is +15.00 EV and
	// EV() divides by 100. EffectiveIV adds it to IndividualValue. Existing
	// cards have 0.
	EffortValue int

	Metadata CardMetadata
	OwnedAt  time.Time

	OwnedBy *Player
	Type    *CardType
}

func (Card) Configure(b *ant.ModelBuilder[Card]) {
	b.Table("cards")
	b.Column(&Cards.Metadata).Type("jsonb")
	ant.GenerateKey(b, &Cards.ID, uuid.New)
	b.BelongsTo(&Cards.OwnedBy).ForeignKey(&Cards.PlayerID)
	b.BelongsTo(&Cards.Type).ForeignKey(&Cards.CardType)
}

type CardType struct {
	ID          string
	Name        string
	Categories  []string
	SCategories string `ant:"column=s_categories"`

	// Credits names who made the card, keyed by credit kind ("author"
	// for an OC's creator, "image_author" for who drew the art). It
	// mirrors the card definition's credits and is empty for most
	// cards.
	Credits map[string]string
}

func (CardType) Configure(b *ant.ModelBuilder[CardType]) {
	b.Table("card_types")
	b.NoTimestamps()
	b.Column(&CardTypes.Credits).Type("jsonb")
}

type Cookie struct {
	ID        string
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID  string
	ExpiresAt time.Time

	Player *Player
}

func (Cookie) Configure(b *ant.ModelBuilder[Cookie]) {
	b.Table("cookies")
	b.BelongsTo(&Cookies.Player).ForeignKey(&Cookies.PlayerID).OnDelete(ant.Cascade)
}

type AuthState struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID    *string
	RedirectURI string
	ExpiresAt   time.Time
	Type        AuthStateType

	Player *Player
}

func (AuthState) Configure(b *ant.ModelBuilder[AuthState]) {
	b.Table("auth_states")
	ant.GenerateKey(b, &AuthStates.ID, uuid.New)
	b.BelongsTo(&AuthStates.Player).ForeignKey(&AuthStates.PlayerID).OnDelete(ant.SetNull)
}

type Daily struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string `ant:"unique"`
	// HasVoted marks a vote that waits for /daily: votes paid that way until
	// they paid on arrival. TODO(votes): drop it with votes.ClaimPending.
	HasVoted   bool
	LastVoteAt time.Time
	Streak     int64
	// LastVoteReward is what the last vote paid, shown again by /daily.
	// nil until a vote pays on arrival.
	LastVoteReward ant.JSON[*VoteReward]
}

// VoteReward is what one vote paid, stored as jsonb on the player's daily
// row. A gift added later (a box) becomes a new field: rows written before
// it read it as zero.
type VoteReward struct {
	Liens int64 `json:"liens"`
}

func (Daily) Configure(b *ant.ModelBuilder[Daily]) {
	b.Table("dailies")
}

// DungeonPickup is one thing a player grabbed in a dungeon run: which
// pickup it was (per room, so the same spot never pays twice), its kind
// ("liens" or a "box:*" kind) and how much it gave. A run stores these in a
// jsonb column and they are paid once, when the run ends.
type DungeonPickup struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Amount int    `json:"amount"`
}

// Dungeon is one dungeon run: where the player is, what they took, and what
// the engine needs to rebuild the floor from Seed.
type Dungeon struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string
	Seed     int64
	Status   DungeonStatus

	// FloorVersion is the generator version that built the run's floor, so
	// a rebuild mid-run draws the same rooms. Runs before the versioned
	// generator hold 1.
	FloorVersion int

	GuildID   string
	ChannelID string
	CardID    uuid.UUID

	// Room and HP keep the run's position and health between saves.
	Room int
	HP   float64

	// Cleared, Opened and Taken keep the run's progress as jsonb: the rooms
	// cleared, the cracked walls opened ("<room>-<dir>") and the pickups
	// taken.
	Cleared ant.JSON[[]int]
	Opened  ant.JSON[[]string]
	Taken   ant.JSON[[]DungeonPickup]

	LastSeenAt time.Time
	EndedAt    *time.Time // nil while the run is active
}

func (Dungeon) Configure(b *ant.ModelBuilder[Dungeon]) {
	b.Table("dungeons")
	ant.GenerateKey(b, &Dungeons.ID, uuid.New)
	// A new run starts active when the code leaves Status empty.
	b.Column(&Dungeons.Status).Default("'active'")
	// One active run per player: /dungeons checks it, the index
	// enforces it. Finished runs may pile up.
	b.Index(&Dungeons.PlayerID).Unique().Name("dungeons_one_active_idx").Where("status = 'active'")
}

// DuelStatus is where a duel is in its life.
type DuelStatus string

const (
	DuelPending  DuelStatus = "pending"
	DuelActive   DuelStatus = "active"
	DuelFinished DuelStatus = "finished"
	DuelDeclined DuelStatus = "declined"
	DuelExpired  DuelStatus = "expired"
)

// DuelEndReason says why a duel stopped.
type DuelEndReason string

const (
	DuelEndKnockout    DuelEndReason = "knockout"
	DuelEndTurnCap     DuelEndReason = "turn_cap"
	DuelEndForfeit     DuelEndReason = "forfeit"
	DuelEndTimeout     DuelEndReason = "timeout"
	DuelEndScriptError DuelEndReason = "script_error"
)

// DuelFighter is one side's fighter snapshot, taken when the duel is
// accepted: the duel replays from it, so the fight never needs the live
// cards again.
type DuelFighter struct {
	CardType string  `json:"card_type"`
	Level    int64   `json:"level"`
	IV       float64 `json:"iv"`
	Rarity   int     `json:"rarity"`
	Buffs    int     `json:"buffs"`
}

// DuelChoices is one resolved turn: the challenger's and the opponent's
// moves, each an attack id or "semblance".
type DuelChoices [2]string

// Duel is a duel between two players. A fight is stored as its inputs:
// fighters, seed and resolved choices. Resuming means replaying, so no
// engine state is ever serialised.
type Duel struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	ChallengerID string
	OpponentID   string

	ChallengerCardID *uuid.UUID // set when challenging
	OpponentCardID   *uuid.UUID // set when accepted

	Fighters ant.JSON[[]DuelFighter]
	Seed     int64
	Choices  ant.JSON[[]DuelChoices]
	PendingA ant.JSON[*string] // choice made this turn, nil until picked
	PendingB ant.JSON[*string]
	MissedA  int // consecutive turn timeouts
	MissedB  int

	Status    DuelStatus
	WinnerID  *string        // nil with a finished duel is a draw
	EndReason *DuelEndReason // nil until finished

	ChannelID string
	MessageID string

	TurnDeadline time.Time

	Challenger *Player
	Opponent   *Player
}

func (Duel) Configure(b *ant.ModelBuilder[Duel]) {
	b.Table("duels")
	ant.GenerateKey(b, &Duels.ID, uuid.New)
	b.BelongsTo(&Duels.Challenger).ForeignKey(&Duels.ChallengerID)
	b.BelongsTo(&Duels.Opponent).ForeignKey(&Duels.OpponentID)
}

type GithubStar struct {
	ID        int64
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string `ant:"unique"`
	// GithubUserID is the GitHub account that verified the star, nil until
	// one did. It is unique so one GitHub account pays one Discord account.
	GithubUserID *string `ant:"unique"`
	HasStarred   bool
	// RewardedAt is when the star's box was given, nil while unpaid. Stars
	// verified before the reward existed have HasStarred set and no
	// RewardedAt, and are paid on their next /star.
	RewardedAt *time.Time
}

func (GithubStar) Configure(b *ant.ModelBuilder[GithubStar]) {
	b.Table("github_stars")
}

type Listing struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string
	CardID   uuid.UUID
	Price    int64
	Note     string

	OwnedBy *Player
	Card    *Card
}

func (Listing) Configure(b *ant.ModelBuilder[Listing]) {
	b.Table("listings")
	ant.GenerateKey(b, &Listings.ID, uuid.New)
	b.BelongsTo(&Listings.OwnedBy).ForeignKey(&Listings.PlayerID)
	b.BelongsTo(&Listings.Card).ForeignKey(&Listings.CardID)
}

type LootBox struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string
	Type     LootBoxType

	// CardTypeID is the card a special box was granted for: opening one
	// yields exactly that card. Nil means any card.
	CardTypeID *string

	// SetID is the set a special set box rolls from: only cards whose
	// categories carry it come out. Nil means any card.
	SetID *string
}

func (LootBox) Configure(b *ant.ModelBuilder[LootBox]) {
	b.Table("loot_boxes")
	ant.GenerateKey(b, &LootBoxes.ID, uuid.New)
}

// Trade is an offer of cards and liens from one player to another. The
// Offer fields are what the initiator gives; the Receive fields are what the
// receiver gives back.
type Trade struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	InitiatorID  string
	ReceiverID   string
	OfferCards   []string
	ReceiveCards []string
	OfferLiens   int64
	ReceiveLiens int64

	Status     TradeStatus
	ExpiresAt  time.Time
	ClosedAt   *time.Time
	FailReason *string

	// ParentID is the offer this one counters.
	ParentID *uuid.UUID

	Initiator *Player
	Receiver  *Player
}

func (Trade) Configure(b *ant.ModelBuilder[Trade]) {
	b.Table("trades")
	ant.GenerateKey(b, &Trades.ID, uuid.New)
	b.BelongsTo(&Trades.Initiator).ForeignKey(&Trades.InitiatorID)
	b.BelongsTo(&Trades.Receiver).ForeignKey(&Trades.ReceiverID)
}

// ActivityLaunch says where one player's Activity should land in one
// Activity instance: the bot records it when a command launches the
// Activity, keyed by the instance id Discord returns for that launch, and
// the Activity reads it with its own instance id. A launch never reaches
// another instance, so no launch needs to clear or outrun another.
type ActivityLaunch struct {
	InstanceID string
	PlayerID   string
	// Kind is the view the launch is for: one of the Launch* kinds.
	Kind string
	// TargetID and TradeID point a trade launch at an offer form or an
	// offer; both nil means the inbox.
	TargetID *string
	TradeID  *uuid.UUID
	// GameID is what a game launch is for: the dungeon run, the duel or the
	// arena the player pressed for.
	GameID *uuid.UUID
	// ChannelID is the guild channel the command ran in, "" in a DM: a box
	// launch announces big pulls there.
	ChannelID string
	// Landed is set once the Activity has landed on the launch's view, so
	// a reload does not land it there again.
	Landed    bool
	CreatedAt time.Time
}

// The kinds of Activity launch.
const (
	LaunchTrade = "trade"
	LaunchBoxes = "boxes"
	// LaunchHome is /play: the Activity opens on Home.
	LaunchHome = "home"
	// The game launches: GameID names the dungeon run, the duel, the Grimm
	// fight, the guild arena or the card to upgrade that the Activity
	// should open, ahead of the order it uses without a launch.
	LaunchDungeon = "dungeon"
	LaunchDuel    = "duel"
	LaunchGrimm   = "grimm"
	LaunchArena   = "arena"
	// LaunchUpgrade is /upgrade: the Activity opens its Forge on the card
	// GameID names.
	LaunchUpgrade = "upgrade"
)

// GameLaunches are the kinds of launch that land on a game.
var GameLaunches = []string{LaunchDungeon, LaunchDuel, LaunchGrimm, LaunchArena, LaunchUpgrade}

func (ActivityLaunch) Configure(b *ant.ModelBuilder[ActivityLaunch]) {
	b.Table("activity_launches")
	b.CompositeKey(ant.F(&ActivityLaunches.InstanceID), ant.F(&ActivityLaunches.PlayerID))
	// The purge finds old rows by age.
	b.Index(&ActivityLaunches.CreatedAt)
}

type Auction struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID       string
	CardID         uuid.UUID
	TimeExtensions int
	EndsAt         time.Time

	// GuildID is the server the auction was started from, nil from a DM.
	GuildID *string

	OwnedBy *Player
	Card    *Card
	Bids    []AuctionBid
}

func (Auction) Configure(b *ant.ModelBuilder[Auction]) {
	b.Table("auctions")
	ant.GenerateKey(b, &Auctions.ID, uuid.New)
	b.BelongsTo(&Auctions.OwnedBy).ForeignKey(&Auctions.PlayerID)
	b.BelongsTo(&Auctions.Card).ForeignKey(&Auctions.CardID)
	b.HasMany(&Auctions.Bids).ForeignKey(&AuctionBids.AuctionID).OnDelete(ant.Cascade)
}

type AuctionBid struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	AuctionID uuid.UUID
	PlayerID  string
	Price     int64

	Player *Player
}

func (AuctionBid) Configure(b *ant.ModelBuilder[AuctionBid]) {
	b.Table("auction_bids")
	ant.GenerateKey(b, &AuctionBids.ID, uuid.New)
	b.BelongsTo(&AuctionBids.Player).ForeignKey(&AuctionBids.PlayerID)
}

// ExpeditionKind says what a card was sent to do.
type ExpeditionKind string

const (
	ExpeditionMission ExpeditionKind = "mission"
	ExpeditionHunt    ExpeditionKind = "hunt"
)

// ExpeditionStatus is where an expedition is in its life.
type ExpeditionStatus string

const (
	ExpeditionActive ExpeditionStatus = "active"
	ExpeditionDone   ExpeditionStatus = "done"
)

// Expedition is a card away on a mission or a hunt. The card is unavailable
// while it runs; the end job grants the rewards and makes it available again.
// Flavor is the v2 story picked at start; empty on older rows, which then
// get today's plain messages.
// Deleting the card drops the expedition (cascade): the end job then finds
// nothing and completes without rewards.
type Expedition struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string
	CardID   uuid.UUID
	Kind     ExpeditionKind
	Flavor   string
	EndsAt   time.Time
	Status   ExpeditionStatus

	Player *Player
	Card   *Card
}

func (Expedition) Configure(b *ant.ModelBuilder[Expedition]) {
	b.Table("expeditions")
	ant.GenerateKey(b, &Expeditions.ID, uuid.New)
	b.BelongsTo(&Expeditions.Player).ForeignKey(&Expeditions.PlayerID)
	b.BelongsTo(&Expeditions.Card).ForeignKey(&Expeditions.CardID).OnDelete(ant.Cascade)
}

// CardUpgradeSession is one push-your-luck /upgrade minigame on one card.
// It carries what the card's EV was at start, the unbanked pile won so far
// (lost on a miss) and how long the session may stay idle; both EV values
// are centi-EV (integer hundredths). The entry fee was already taken when
// the session opened; banking applies the unbanked pile to the card. One
// open session per card.
type CardUpgradeSession struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string
	CardID   uuid.UUID

	// StartEV is the card's centi-EV when the session opened: a miss leaves
	// the card here.
	StartEV int
	// Unbanked is the centi-EV won since the session opened, lost on a miss.
	Unbanked int
	Pushes   int
	Fee      int64
	Status   UpgradeStatus
	// ExpiresAt is when an idle session auto-banks.
	ExpiresAt time.Time

	Player *Player
}

func (CardUpgradeSession) Configure(b *ant.ModelBuilder[CardUpgradeSession]) {
	b.Table("card_upgrade_sessions")
	ant.GenerateKey(b, &CardUpgradeSessions.ID, uuid.New)
	b.BelongsTo(&CardUpgradeSessions.Player).ForeignKey(&CardUpgradeSessions.PlayerID)
}

// Arena is a server raid against one shared Grimm boss. The fights of its
// participants are kind=arena PveFight rows; every resolved turn adds the
// boss damage it dealt to DamageDealt, until the pool empties or the
// deadline passes.
type Arena struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	GuildID   string
	ChannelID string
	MessageID string

	BossType  string
	BossLevel int64

	MaxHealth   int
	DamageDealt int

	Status ArenaStatus

	EndsAt time.Time
}

func (Arena) Configure(b *ant.ModelBuilder[Arena]) {
	b.Table("arenas")
	ant.GenerateKey(b, &Arenas.ID, uuid.New)
}

// PveFight is a fight against a computer-played Grimm, stored like a duel:
// its inputs, replayed to resume. A solo fight pays the player on a win; an
// arena fight only reports the boss damage it dealt, which its arena adds up.
type PveFight struct {
	ID        uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	PlayerID string
	CardID   uuid.UUID

	Kind    PveKind // "solo" or "arena"
	ArenaID *uuid.UUID

	Fighters ant.JSON[[]DuelFighter] // [player card, grimm]
	Seed     int64
	Choices  ant.JSON[[]DuelChoices] // [player, grimm]
	Missed   int                     // consecutive turn timeouts

	Status PveStatus  // "active" or "finished"
	Result *PveResult // nil until finished

	BossDamage int

	ChannelID string
	MessageID string

	TurnDeadline time.Time

	Player *Player
}

func (PveFight) Configure(b *ant.ModelBuilder[PveFight]) {
	b.Table("pve_fights")
	ant.GenerateKey(b, &PveFights.ID, uuid.New)
	b.BelongsTo(&PveFights.Player).ForeignKey(&PveFights.PlayerID)
}

// PlayerBadge records that a player holds a badge. (PlayerID, BadgeID) is the
// key, so awarding a badge twice is harmless. Badges are permanent: deleting
// the player drops the row, nothing else does.
type PlayerBadge struct {
	PlayerID string
	BadgeID  string
	EarnedAt time.Time

	Player *Player
}

func (PlayerBadge) Configure(b *ant.ModelBuilder[PlayerBadge]) {
	b.Table("player_badges")
	b.NoTimestamps()
	b.CompositeKey(ant.F(&PlayerBadges.PlayerID), ant.F(&PlayerBadges.BadgeID))
	b.BelongsTo(&PlayerBadges.Player).ForeignKey(&PlayerBadges.PlayerID).OnDelete(ant.Cascade)
}

// Veteran is one entry of the v1 import: a Discord id that played the old
// game, with the set box's team for the welcome-back pack. Most rows belong
// to people with no v3 player yet, so there is no foreign key. SetID and
// CardName describe the pack until it is claimed: a claim clears them and
// stamps ClaimedAt, leaving nothing to claim twice. ImportedAt is when the
// row was imported; unclaimed rows older than a year stop being claimable.
type Veteran struct {
	DiscordID string
	SetID     *string
	CardName  *string

	// ImportedAt defaults to now(): an import leaves it to the database.
	ImportedAt time.Time
	ClaimedAt  *time.Time
}

func (Veteran) Configure(b *ant.ModelBuilder[Veteran]) {
	b.Table("veterans")
	b.NoTimestamps()
	b.Key(&Veterans.DiscordID)
	b.Column(&Veterans.ImportedAt).Default("now()")
}
