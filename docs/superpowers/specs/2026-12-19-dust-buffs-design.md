# Dust buffs: spend Dust to buff cards (#139)

Date: 2026-12-19 · Status: draft design, defaults open to owner veto

## Why

Gold stars were meant to replace v2's arms and minions, but only the earning
side was ported. `models.Card.Buffs` already feeds `cards.ComputeStats`, and
duels, PvE, dungeons, `/compare` and the duel render already read it, but
nothing ever increments it, so every card has 0 buffs. The currency's only use
is the 5 star special box, and it earns about one star every 57 levels.

The EV upgrade spec (2026-12-17) left buffs to this issue: liens buy EV through
a luck minigame, and Dust buys buffs on a separate track. This spec finishes
that split and renames the currency so it fits the lore.

## Goals

- Dust has a real use: a scarce, permanent, **guaranteed** card buff. It
  contrasts with the EV forge, which is a lien gamble.
- Buffing a card is a deliberate choice: Dust is scarce enough that a player
  picks one or two favourite cards.
- One currency name everywhere (bot, Activity, web, ledger, DB).
- Every number in one rules table, pinned in a rulebook golden.

## Non-goals

- Badges (they stay in #137).
- Removing buffs, refunds or moving buffs between cards.
- Dust trading or market listings for Dust.
- Changing the EV forge.

## Anti-goals

- Buffs that outclass rarity: a buffed Common must not beat an unbuffed
  Collector of the same level and Value.
- Dust as a lien sink in disguise: no lien price for Dust and no Dust for liens.

## Decisions (defaults, vetoable)

| Question from #139 | Default | Why |
|---|---|---|
| Name | **Dust crystals** (short form "Dust", icon ◆) | Dust is crystals in RWBY. The ledger already says `dust`. |
| Buff cap per card | **3** | One buff is ×1.17 health and damage, three are ×1.60. Collector over Common is ×2.12, so 3 buffs stay under a rarity jump. v2 capped at 2. |
| Cost per buff | **Rising: 3, 6, 10** (19 to max) | The first buff is reachable early and the cap is a long goal. |
| Where | **`/buff <card>` plus a Buff button on `/info`**, then a Dust panel in the Activity forge | Matches how `/upgrade` shipped (command first, Activity second). |
| Income | **Level-ups: 1 guaranteed every 10 levels, plus the existing 17.5% roll for a second one. Dungeons: a won run has a 20% chance of 1 Dust.** | Today's rate (one per ~57 levels) can't buy a single buff before level 150. |
| Special box | **Stays at 5 Dust** | It gives Dust a second use and a real choice between a box and a buff. |

What a buff does (from the existing `ComputeStats`, scaling only the
level part of each stat):

| Buffs | Health, damage | Aura | Healing | Armor |
|---|---|---|---|---|
| 1 | ×1.17 | ×1.13 | ×1.12 | ×1.08 |
| 2 | ×1.37 | ×1.28 | ×1.25 | ×1.17 |
| 3 | ×1.60 | ×1.44 | ×1.39 | ×1.27 |

## Design

### 1. Rename gold stars to Dust

- Migration `00027_rename_gold_stars_to_dust`: `ALTER TABLE players RENAME
  COLUMN gold_stars TO dust`. Regenerate `schema.snapshot.json`.
  `00026_add_monitoring` reads `gold_stars` and stays as it is; the monitoring
  queries that read it today (`internal/monitor/rollup.go`,
  `web/admin/monitoring/players.go`) move to `dust`.
- Go: `Player.GoldStars` → `Player.Dust`, `CurrencyGoldStars` →
  `CurrencyDust`, `PlayerLevelUpRewards.GoldStars` → `.Dust`.
  `ledger.Dust` and `SpendDust` keep their names; their comments drop "gold
  stars".
- Commands: `/admin give-gold-stars` becomes `/admin give-dust`; the old name
  is removed. Command sync drops it on deploy.
- Player docs: the currency table and `/shop` row in `docs/index.md`.
- Copy: `/profile`, `/shop`, level-up DM ("1 Dust crystal" / "3 Dust
  crystals"), `/admin` replies, rulebook goldens (`make rules`).
- Activity API: `goldStars` JSON field → `dust` in `web/activity/shop.go`,
  `www/src/lib/activity/api.ts` and `Shop.svelte`. Server and client ship
  together, so there is no compatibility shim.

### 2. Buff rules (`internal/buffs`)

A pure package next to `internal/upgrade`:

```go
const MaxBuffs = 3
var Costs = [MaxBuffs]int64{3, 6, 10} // Cost of buff n+1 on a card at n buffs.
func Cost(buffs int) (price int64, ok bool) // ok is false at the cap.
```

`testdata/rules.golden` pins the cap, the cost table, the total to max, the
stat multipliers above, and one sample card's stats at 0 to 3 buffs.

### 3. Applying a buff (`buffs.Apply`)

One transaction, same locking pattern as `upgrade.StartAt`:

1. Lock the player row, then the card row `FOR UPDATE`.
2. Refuse when the card is missing, not owned by the player, not `Available`
   (listed on the market or at auction) or in an open trade
   (`trades.CardInOpenTrade`): `ErrCardUnavailable`.
3. Refuse at the cap: `ErrMaxBuffs`.
4. Refuse when the card's buffs no longer match what the player confirmed:
   `ErrStale`. This stops a double click from buying two buffs.
5. `ledger.SpendDust(price, SourceBuff, WithCard(cardID))` with a new
   `SourceBuff = "buff"`; refuse on a short balance: `ErrNotEnoughDust`.
6. `Buffs++`, then record a new `ledger.KindCardBuffed` event (card, buffs
   after, price), documented in `kinds.go` with its required keys.

Buffs belong to the card: they travel with trades, market sales and auctions,
like EV. The release payout ignores buffs, so releasing never pays back Dust.
No refunds in any case.

### 4. Discord: `/buff`

- `/buff <card>` uses the shared card selector (`inventory/cardref`), like
  `/upgrade`. A **Buff** button joins **Upgrade** on the `/info` view.
- The screen shows the card, its rarity with buff marks (`♡ Rare ++`), the
  stat line before and after (health, damage, aura), the price, the player's
  Dust, and a **Buff (6 ◆)** button. The button carries the expected buff
  count (step 4 above). At the cap, or when the player can't afford it, the
  button is disabled and the reason is shown.
- Confirming edits the message into a result: new buff count and new stats.
  Only the invoker can press the button.

### 5. Activity: Dust panel in the forge

- `POST /apis/activity/buff` `{cardId, expectedBuffs}` → the card's new view
  and the player's Dust. `GET` on the forge's existing card payload gains
  `buffs`, `buffCost` and `maxBuffs`.
- The forge screen gets a Dust panel under the EV controls: buff pips (filled
  ◆ per buff, empty to the cap), the price and one Buff button. The design
  system gets a `--ra-dust` token (a cyan in the Dust palette) if it lacks
  one, before the panel uses it. A short crystal shimmer on success, off under
  `prefers-reduced-motion`.
- `forge-preview` gains `?scene=buff` and `?scene=buffmax` so the panel can
  be checked without the bot; served on a Tailscale-reachable dev port.

### 6. Income

- `rollRewards` (level-ups): every 10 levels, 1 Dust guaranteed, plus the
  existing 17.5% chance of one more. The notifications golden shows it.
- Dungeons: a won run has a 20% chance (`DustChance` in `internal/dungeons`)
  to add 1 Dust to the reward, credited with `ledger.Dust(...,
  SourceDungeon)` in `finishActiveTx`, and listed in the finish message and
  the announcement. A lost run pays no Dust.

Rough pace, to check against the monitoring data after a week: a player who
levels 10 times a week and wins 5 dungeon runs earns about 2.2 Dust a week,
so their first buff takes 1 to 2 weeks and one card at the cap takes about 2
months. The constants are in the golden, so retuning is a visible diff.

### 7. Admin monitoring

The economy page already charts `dust.change` by source. `buff` becomes a new
sink source and `dungeon` a new Dust source; check that both get a stable
chart color.

## Testing

- `internal/buffs`: rules golden; `apply_db_test.go` covers success, the cap,
  a short balance, a stale count, a listed card, a card in a trade, a card
  owned by someone else, and two concurrent applies (exactly one spends).
- Migration test: `gold_stars` values survive the rename.
- `/buff` handler test with the existing command test helpers.
- `web/activity` handler test for `POST /buff`.
- www: vitest for the panel's states, `npm run check`, prettier, and the
  `forge-preview` scenes rendered in a screenshot.
- `go test -p 1 ./...` with `TEST_DATABASE_URL` set.

## Milestones

1. Rename (section 1). Ships on its own: no behavior change.
2. Rules, `Apply`, `/buff`, `/info` button, income (sections 2, 3, 4, 6, 7).
3. Activity Dust panel (section 5).

## Left to the builder

- Exact copy and embed layout within the sketch above.
- Whether the dungeon Dust appears as a pickup in the boss room or only in the
  reward summary (summary only is simpler and is the default).
