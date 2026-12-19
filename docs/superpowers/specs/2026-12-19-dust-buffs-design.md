# Dust buffs: spend Dust to buff cards (#139)

Date: 2026-12-19 · Status: draft design, owner review 2 applied (✨ icon, Activity in scope, Dust mine room, Dust only on a won run)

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
| Name | **Dust crystals** (short form "Dust", icon ✨, owner's choice) | Dust is crystals in RWBY. The ledger already says `dust`. |
| Buff cap per card | **3** | One buff is ×1.17 health and damage, three are ×1.60. Collector over Common is ×2.12, so 3 buffs stay under a rarity jump. v2 capped at 2. |
| Cost per buff | **Rising: 3, 6, 10** (19 to max) | The first buff is reachable early and the cap is a long goal. |
| Where | **Both: `/buff <card>` plus a Buff button on `/info`, and a Dust panel in the Activity forge** (owner's choice) | Same rules and the same `buffs.Apply` behind both. |
| Income | **Level-ups: 1 guaranteed every 10 levels, plus the existing 17.5% roll for a second one. Dungeons: a rare Dust mine room holds a crystal** (owner's choice: found in a room, not won by finishing). | Today's rate (one per ~57 levels) can't buy a single buff before level 150. |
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
  Dust, and a **Buff (6 ✨)** button. The button carries the expected buff
  count (step 4 above). At the cap, or when the player can't afford it, the
  button is disabled and the reason is shown.
- Confirming edits the message into a result: new buff count and new stats.
  Only the invoker can press the button.

### 5. Activity: Dust panel in the forge

The Activity ships with the command, in the same milestone, on the same
`buffs.Apply`.

- `POST /apis/activity/buff` `{cardId, expectedBuffs}` returns the card's new
  view and the player's Dust. It maps `ErrMaxBuffs`, `ErrNotEnoughDust`,
  `ErrStale` and `ErrCardUnavailable` to the same error shape the upgrade
  endpoints use. The forge's existing card payload gains `buffs`, `buffCost`
  (null at the cap) and `maxBuffs`, and its player payload gains `dust`.
- The forge screen gets a Dust panel under the EV controls: one pip per buff
  slot (a lit ✨ per buff, a dim one up to the cap), the stat line before and
  after, the price, the player's Dust and one **Buff** button. At the cap the
  button gives way to a "Fully buffed" label; when the player is short, it is
  disabled with the amount missing.
- Success plays a short crystal shimmer on the card and lights the new pip,
  with a sound from the existing game sound set. Both are off under
  `prefers-reduced-motion` (the pip still lights).
- Design system first: if `@rwby/design-core` has no Dust color, add a
  `--ra-dust` token (and its glow) there, then use it in the panel, the shop's
  Dust price and the dungeon crystal.
- The Activity card list and the card detail show the buff count next to EV
  (`EV +6 · ✨2`), only when the card has buffs.
- `forge-preview` gains `?scene=buff` (affordable), `?scene=buffshort` (not
  enough Dust) and `?scene=buffmax` (at the cap), so the panel can be checked
  without the bot, on a Tailscale-reachable dev port.

### 6. Income

**Level-ups.** In `rollRewards`, every 10 levels pays 1 Dust guaranteed, plus
the existing 17.5% chance of one more. The notifications golden shows it.

**Dungeons: the Dust mine room.** Finishing a run pays no Dust. Instead, a
rare new room holds a Dust crystal lying on the floor, guarded by Grimm.

- New role `dust` in `internal/dungeons/rooms.go` and a new template marker
  `*` (a crystal) in the legend. A `dust` template has exactly one `*` and at
  least one Grimm spawn; validation enforces both. The first template,
  `dust-mine-1.txt`, is a cave of crystal veins (decoration) around the
  crystal, with a difficulty 3 guard whatever the room's depth.
- **Rarity: 1 floor in 10** (`DustRoomChance = 0.10`). The room takes the
  place of a fight room in a dead end (one door), never the start, boss,
  treasure, Ambrosius or secret room. With no free dead end, the floor has no
  mine. It shows on the minimap like other rooms once seen, with a ✨ icon.
- **Determinism.** `Generate(seed)` must keep building today's floors for
  today's seeds, because a run in progress rebuilds its floor from its seed.
  So the mine is a post pass after the per-room seeds are drawn, using its own
  generator (`seed ^ dustSeed`): it picks the room, swaps the role and the
  template and keeps the room's seed. A floor without a mine is identical to
  today's. Runs already active when this deploys keep their floors: the run
  row gains `floor_version` (existing rows 1, new runs 2), and only version 2
  floors run the mine pass. The floor golden pins one seed with a mine and
  checks that a seed without one is unchanged.
- **Loot.** The `*` marker becomes a pickup of the new kind `dust` (id
  `r<room>-d`), amount 1, or 2 on a 25% roll from the room's loot seed. Like
  the other pickups, it is only taken by walking over it, and is recorded in
  the run's Taken list.
- **Payout.** `dungeons.Payout` gains `Reward.Dust`. Dust taken is paid
  **only on a won run** (owner's choice): a knockout, an idle abandon or a
  player's abandon pays no Dust at all, while Liens and boxes keep their
  halved payout. The crystal is a reason to finish the run. It is credited
  with `ledger.Dust(..., SourceDungeon)` in `finishActiveTx` and listed in the
  result message and the announcement; a lost run's result says the crystal
  was lost.
- **Client.** `drawRoom.ts` draws the crystal pickup and the veins,
  `Dungeon.svelte` labels the pickup `✨ 1` and plays the pickup sound, and
  `minimap.ts` gets a `dust` icon. A dev-only dungeon preview with a fixed
  seed that rolls a mine shows the room without the bot.

Rough pace, to check against the monitoring data after launch: a player who
gains 10 levels and plays 5 runs a week earns about 1.2 Dust from levels and
0.6 from mines, so about 1.8 a week. Their first buff takes about 2 weeks and
one card at the cap about 10 weeks. Every constant is in a golden, so
retuning is a visible diff.

### 7. Admin monitoring

The economy page already charts `dust.change` by source. `buff` becomes a new
sink and `dungeon` a new Dust source; check that both get a stable chart
color. The dungeon page gains how many mines were found and how many crystals
were taken.

## Testing

- `internal/buffs`: rules golden; `apply_db_test.go` covers success, the cap,
  a short balance, a stale count, a listed card, a card in a trade, a card
  owned by someone else, and two concurrent applies (exactly one spends).
- Migration tests: `gold_stars` values survive the rename; existing dungeon
  rows get `floor_version` 1.
- `/buff` handler test with the existing command test helpers.
- `web/activity` handler test for `POST /buff` and its error mapping.
- Dungeons: room validation for `dust` templates; floor golden (a seed with a
  mine, a seed without one unchanged, version 1 floors never get one); a
  simulation over 10,000 seeds pinning the mine rate near 10%; payout tests
  for Dust paid on a win and zero on a knockout and an abandon; `run_loot` test for the
  crystal's amount and id.
- www: vitest for the panel's states and the crystal pickup label,
  `npm run check`, prettier, and the `forge-preview` and dungeon preview
  scenes rendered in screenshots.
- `go test -p 1 ./...` with `TEST_DATABASE_URL` set.

## Milestones

1. **Rename** (section 1). Ships on its own: no behavior change.
2. **Buffs everywhere**: rules, `Apply`, `/buff`, the `/info` button and the
   Activity Dust panel (sections 2 to 5), plus the level-up income.
3. **Dust mine**: the room, its loot, payout, client drawing and monitoring
   (sections 6 and 7).

## Left to the builder

- Exact copy, embed layout and the mine template's shape, within the sketches
  above.
- The crystal's pixel art and shimmer, built on the design system tokens.
