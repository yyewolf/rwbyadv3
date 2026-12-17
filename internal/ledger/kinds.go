// Package ledger is the only writer of player balances. Every change to a
// player's liens or dust goes through one entry point, which applies the
// balance update and records an event in the same transaction, so a record
// can never silently disagree with a balance. Nothing in the ledger ever
// updates or deletes a recorded event.
//
// The supply rule: for every player, SUM(liens_delta) over their events
// equals liens + liens_in_auction (and the same for dust over GoldStars).
// Escrow moves balance between the wallet and LiensInAuction, so it carries
// a zero delta; every entry point here keeps the rule exact.
package ledger

// Kind is the type of a recorded event, e.g. liens.change.
type Kind string

// Source is the feature an event came from, e.g. daily or auction.
type Source string

// Data shapes: what each kind records in Event.Data, beyond the typed
// columns. Exact keys are the caller's; keep them stable once written.
// Numbers end up as JSON numbers in jsonb and come back as json.Number.
//
//   - liens.change: no required keys; callers add what the flow needs
//     (WithRef names the trade, listing or run it came from).
//   - liens.escrow: wallet (the wallet delta, negative when liens leave it)
//     and escrow (the LiensInAuction delta); LiensDelta is always 0.
//   - dust.change: no required keys.
//   - liens.opening, dust.opening: no keys; written by the 00025 migration
//     for the balances players already had.
//   - card.created: type (card type id), rarity (rarity name), iv (the
//     card's IV percentage).
//   - card.moved: how (why it moved), from (the previous owner id or
//     location), type, rarity. Type and rarity are required: every move is
//     auditable without a cards lookup.
//   - card.released: type, rarity, payout (the liens refunded, when any).
//   - card.upgraded: ev_before, ev_after (the card's EV), liens (spent).
//   - box.given: box (the box type).
//   - box.opened: box (the box type), contents (what came out of it).
//   - listing.created: price, type, rarity.
//   - listing.sold: price, fee (the market's cut).
//   - auction.won: price (the winning bid).
//   - trade.accepted: sent and got (the cards each side gave), liens (the
//     liens amount, when any). Both sides' rows share the trade's RefID.
//   - player.joined: no keys.
//   - player.levelup: level (the new level).
//   - badge.granted: badge (the badge id).
//   - daily.claimed: streak (the day of the streak, when known).
//   - admin.give_liens: amount. The kind itself carries a zero delta: the
//     money is the liens.change row with Source admin alongside it.
//   - admin.give_dust: amount; likewise a zero delta, the money in the
//     dust.change row with Source admin.
//   - admin.give_box: box; zero deltas like every admin.* kind.
//   - admin.other: no required keys; whatever the action needs.
const (
	// Money.
	KindLiensChange Kind = "liens.change"
	KindLiensEscrow Kind = "liens.escrow"
	KindDustChange  Kind = "dust.change"

	// Opening balances, written by the 00025 monitoring migration for every
	// player who existed before the ledger did.
	KindLiensOpening Kind = "liens.opening"
	KindDustOpening  Kind = "dust.opening"

	// Cards.
	KindCardCreated  Kind = "card.created"
	KindCardMoved    Kind = "card.moved"
	KindCardReleased Kind = "card.released"
	KindCardUpgraded Kind = "card.upgraded"

	// Boxes.
	KindBoxGiven  Kind = "box.given"
	KindBoxOpened Kind = "box.opened"

	// Market.
	KindListingCreated Kind = "listing.created"
	KindListingSold    Kind = "listing.sold"
	KindAuctionWon     Kind = "auction.won"

	// Players.
	KindTradeAccepted Kind = "trade.accepted"
	KindPlayerJoined  Kind = "player.joined"
	KindPlayerLevelup Kind = "player.levelup"
	KindBadgeGranted  Kind = "badge.granted"
	KindDailyClaimed  Kind = "daily.claimed"

	// Admin actions. Every admin.* kind carries zero deltas: the money of an
	// admin give is only in the liens.change / dust.change rows it writes
	// with Source admin, so a kind's deltas never depend on who asked.
	KindAdminGiveLiens Kind = "admin.give_liens"
	KindAdminGiveDust  Kind = "admin.give_dust"
	KindAdminGiveBox   Kind = "admin.give_box"
	KindAdminOther     Kind = "admin.other"
)

const (
	SourceDaily   Source = "daily"
	SourceMission Source = "mission"
	SourceDungeon Source = "dungeon"
	SourceArena   Source = "arena"
	SourcePve     Source = "pve"
	SourceDuel    Source = "duel"
	SourceLevelup Source = "levelup"
	SourceShop    Source = "shop"
	SourceTrade   Source = "trade"
	SourceMarket  Source = "market"
	SourceAuction Source = "auction"
	SourceUpgrade Source = "upgrade"
	SourceVeteran Source = "veteran"
	SourceAdmin   Source = "admin"
	SourcePreprod Source = "preprod"
	SourceLootbox Source = "lootbox"
	SourceRelease Source = "release"
	SourceDrop    Source = "drop"
	SourceBegin   Source = "begin"
	SourceOpening Source = "opening"
)
