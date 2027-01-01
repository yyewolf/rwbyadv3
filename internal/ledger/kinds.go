// Package ledger is the only writer of player balances. Every change to a
// player's liens or dust goes through one entry point, which applies the
// balance update and records an event in the same transaction, so a record
// can never silently disagree with a balance. Nothing in the ledger ever
// updates or deletes a recorded event.
//
// The supply rule: for every player, SUM(liens_delta) over their events
// equals liens + liens_in_auction (and the same for dust).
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
//   - card.buffed: buffs_before, buffs_after (the card's buff counts
//     around the change) and price (the Dust it cost). The money is the
//     dust.change row the buff's spend wrote.
//   - card.created: type (card type id), rarity (the rarity level int),
//     iv (the card's IV percentage) and box_type (the box it was rolled
//     from), absent on a card an admin gave (source admin).
//   - card.moved: how ("trade", "market" or "auction"), from (the previous
//     owner id), type (card type id), rarity (the rarity level int). The
//     player is the new owner and OtherPlayerID the old one, so every
//     move is auditable without a cards lookup.
//   - card.released: type, rarity (the rarity level int), payout (the
//     liens refunded).
//   - card.upgraded: ev_before, ev_after (the card's EV) and pushes (the
//     session's push count). A miss records the attempt it ended with
//     equal ev_before and ev_after; the fee's money is the liens.change
//     row the session's start wrote.
//   - box.given: box (the box type), card (the card type a special box
//     yields) or set (the set a special box rolls from), whichever the
//     box carries.
//   - box.opened: box (the box type) and contents (the card type ids it
//     rolled, one per card it made).
//   - listing.created: price, type (card type id), rarity (int).
//   - listing.sold: price, fee (the market's cut), card_type, rarity. One
//     row per side, each naming the other, under the listing's RefID.
//   - auction.won: price (the winning bid). The player is the winner and
//     OtherPlayerID the seller.
//   - trade.accepted: sent and got (the card type ids that side gave and
//     received) and liens (the liens that side gave). Both sides' rows
//     share the trade's RefID.
//   - player.joined: via (where the player started: "command" for /begin,
//     "activity" for the Activity's welcome; absent on older rows).
//   - player.levelup: from and to, the levels around the gain.
//   - badge.granted: badge (the badge id).
//   - daily.claimed: streak (the day of the streak, when known). A vote
//     writes it when it pays; older rows were written by /daily.
//   - admin.give_liens: amount. The kind itself carries a zero delta: the
//     money is the liens.change row with Source admin alongside it.
//   - admin.give_dust: amount; likewise a zero delta, the money in the
//     dust.change row with Source admin.
//   - admin.give_box: box, amount, card and set (the card or set the
//     special boxes yield, when given); zero deltas like every admin.*
//     kind — the boxes themselves are box.given rows.
//   - admin.other: what (the action's name) plus whatever the action needs:
//     give_xp, take_liens, take_dust: amount; give_badge, take_badge: badge;
//     take_boxes: like admin.give_box; give_veteran_pack: set, again;
//     give_card, remove_card: type, rarity, level, iv, ev (points), buffs;
//     edit_card: type, before and after (the changed values only);
//     reset_limits; refill_dungeons: before; set_backpack: before, after;
//     xp_boost: hours (0 ended it); suspend: days (0 is for good);
//     unsuspend; cancel_listing: type, price; cancel_auction: type,
//     refunded (the bid given back, if any); give_everyone: gift, amount,
//     players, active_days, like admin.give_box for boxes. Its ref is on
//     every row the gift wrote.
//   - every admin.* kind: reason, when the admin wrote one. Gifts also: told
//     (the player got a DM) and note (the admin's words in it).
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
	KindCardBuffed   Kind = "card.buffed"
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
	SourceBuff    Source = "buff"
	SourceVeteran Source = "veteran"
	SourceAdmin   Source = "admin"
	SourcePreprod Source = "preprod"
	SourceLootbox Source = "lootbox"
	SourceRelease Source = "release"
	SourceDrop    Source = "drop"
	SourceBegin   Source = "begin"
	SourceStar    Source = "star"
	SourceOpening Source = "opening"
	SourceHunt    Source = "hunt"
)
