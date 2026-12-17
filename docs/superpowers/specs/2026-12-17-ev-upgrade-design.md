# EV upgrade: a lien sink (#134)

Date: 2026-12-17 · Status: approved design, not yet planned

## Why

v3 goes to prod after the preprod design phase, and it needs lien sinks in place
before then. Today almost every lien source grows with level (hunts pay ~1,900 Ⱡ
at level 50, release payouts reach 5,000+), while every sink is a flat price
(classic boxes 1,750, rare boxes 5,000, XP boost 325/h) except the backpack.
A late-game player with a full backpack has nothing to spend on, so liens will
pile up and inflate the market.

Issue #134 asked whether v3 gets v2's `/gamble` or another sink. v2's gamble was
free on a cooldown and probably paid out more than it took, so it would not have
been a sink. Instead, the owner chose a card upgrade that is a short
press-your-luck minigame: luck-based and fast, which justifies a high price and
the chance of losing it. It closes #134.

Most card bots that keep their economies healthy (Karuta's card upgrades, Mudae's
kakera spend) use this kind of sink: players pour currency into the cards they
love, and there is always one more card to work on.

## Goals

- A big, open-ended lien sink that grows with how rich and how invested a
  player is.
- Upgrading feels like a small game: a few seconds, a real decision (push or
  bank), luck on every press.
- Very expensive and hard: a fully upgraded card is rare and costs a fortune.
- Every number in one tunable table, pinned in the rulebook goldens, so it can be
  retuned after launch with the diff visible.

## Non-goals

- Buffs, Dust (renamed gold stars) and Dust expiry. These stay in #139 and get
  their own design later.
- An Activity version of the minigame. Discord buttons only for now.
- Changing the market, trade tax or other sinks.
- Changing how boxes roll Value (IV).

## Anti-goals

- Ruining a card: a failed upgrade never lowers a card below where it started.
- Erasing what a lucky box pull is worth: the rolled Value stays visible and
  unchanged.
- Upgrades being cheap or quick enough that maxed cards become common.

## Approaches considered

- **A. Liens raise buffs** (one track, Dust at milestones). It reuses `Buffs`,
  which is already wired into fights. Rejected by the owner: they want buffs to
  stay Dust's business (#139), on a separate track.
- **B. Liens raise a separate stat (chosen).** It started as "raise IV". The owner
  then reframed it as EV: IV is what the box rolled and EV is what you trained on
  top, as in Pokémon. That keeps the box roll intact.
- **C. Upgrades raise rarity.** Rejected: it waters down rarity for drops and the
  market, and there are only about 5 steps.

For the minigame, the owner chose **push your luck** over a single roll with the
odds shown: it's still fast, and there's a decision in it.

For the EV ceiling, the owner chose **a fixed cap per card (+15)** over letting
IV + EV reach 100. The box roll always matters, and the cap can be raised later.

## Design

### EV on cards

- New column `cards.effort_value` (integer, default 0, 0 to `EVCap`).
  `EVCap = 15`.
- EV belongs to the card: it travels with trades, market sales and auctions.
- Fights use **effective Value = IV + EV** in place of IV, through one helper
  (e.g. `cards.EffectiveIV(card)`). `ComputeStats` is unchanged. Everything that
  snapshots a card for a fight uses the helper: duels engine, PvE state, the live
  store (dungeons, arenas). Effective Value may go above 100 (a 98% card with
  +15 EV fights at 113%). *Owner's decision:* a perfect box card, once upgraded,
  stays ahead of anything a rich player can build from a worse roll.
- Wherever Value is shown, EV is shown next to it: `Value 71.23% · EV +6`.
  That covers `/info`, `/compare` (EV gets its own compared row), the web card
  views and the Activity card list. Box opening shows Value only, since new cards
  have 0 EV.
- The release payout ignores EV *(builder's call: release must never pay back
  what an upgrade cost)*.

### The minigame

Entry points: `/upgrade <card>` (same card selector as other inventory commands)
and an **Upgrade** button on the card's `/info` view.

1. **Start.** The screen shows the card, current EV, the entry fee and the first
   push's odds, with a **Start (fee Ⱡ)** button. Confirming takes the fee
   (atomically, refused if the balance is short) and opens a session. The fee is
   destroyed: that's the sink.
2. **Push.** Each press rolls. On a hit, +1 EV is added to the session's
   *unbanked* pile. On a miss, the session ends and the unbanked pile is lost.
3. **Bank.** Adds the unbanked pile to the card (never above `EVCap`) and ends
   the session.
4. The session also ends when card EV + unbanked reaches `EVCap` (auto-bank).

```
⚒ Ruby Rose · Value 71.23% · EV 6 (+2 unbanked)
Entry paid: 18,000 Ⱡ · Next push: 22%
[Push] [Bank]
```

A miss shows what was lost and the card's unchanged EV. A bank shows the new EV.
Only the owner of the session can press its buttons.

### Pricing and odds (starting values, to tune)

Everything lives in one rules table in a new package (e.g. `internal/upgrade`),
with injectable randomness (`stats.Seed`, same as other rules) so goldens are
deterministic.

- **Entry fee** depends on the card's current EV only (not on IV, rarity or
  level): `fee(ev) = FeeBase × FeeGrowth^ev`. Starting point:
  `FeeBase = 5,000`, `FeeGrowth = 1.2`, giving 5,000 at EV 0, about 12,400 at
  EV 5, about 31,000 at EV 10 and about 64,000 at EV 14.
- **Hit chance** for push number k (0-based) on a card at EV `ev`:
  `p = P0 × PushDecay^k × (1 − EVPenalty × ev)`. Starting point: `P0 = 0.55`,
  `PushDecay = 0.7`, `EVPenalty = 0.04` (so about 22% for the first push at EV 14).
- **+1 EV per hit.**

**Targets the builder tunes toward**, checked by simulation in the golden:
- The first EV point costs about **9,000 Ⱡ** on average (fee ÷ first-push odds),
  which is a few level-50 hunts.
- Taking one card from 0 to 15 EV costs **about 1,000,000 Ⱡ** on average when
  banking after every hit. The starting values give about 1.15M. Pushing past
  the first hit should be worse on average, so it stays a gamble, not the
  optimal play.
- A session at low EV should usually last 1 to 4 pushes.

### Sessions

- Stored in a table (e.g. `card_upgrade_sessions`: card, player, card EV at
  start, unbanked, push count, timestamps), so a restart never loses a session
  someone has paid for.
- One open session per card. Push and bank lock the row, so double-clicks and
  races can't double-roll or double-bank.
- A card that's listed on the market, in an auction or in an open trade can't
  start a session. When banking, if the card has changed owner, nothing is
  applied to it.
- A session left alone for 10 minutes **auto-banks** *(builder's call: walking
  away shouldn't feel like a miss)*. A background job (the same mechanism as
  other timed jobs) or a lazy check on the next interaction both work.
- Buttons follow the existing `internal/commands/ui` helpers.

### Anti-cheese

- Rolls come from an unpredictable server-side source, never from the session
  id, the time, a stored seed or client input, so no one can predict or replay
  a result.
- The fee is never refunded, whatever happens to the card (sold, traded,
  released) or the session.
- Old buttons can't reopen, replay or continue a finished session; every Start
  pays a new fee.
- Already covered above: row locks against double-clicks, owner-only buttons,
  one open session per player, the card ownership check at bank, release
  payout ignoring EV, auction bids already outside the wallet.
- Out of scope, tracked separately: alt accounts feeding liens to a main
  through untaxed trades.

### Rulebook goldens

The package's `testdata/rules.golden` pins: the constants, the fee table for EV
0–14, the first-push odds for each EV, the odds per push at a few EV levels, a
simulated average cost per EV point and to max (seeded, "bank after every hit"
and "push to 2 then bank" strategies), and a few seeded session replays. The
cards golden gains a line showing effective Value feeding stats.

## Left to the builder

- Package layout, migration number, job vs lazy auto-bank.
- Exact copy and embed layout, within the sketch above.
- Tuning the four pricing constants to hit the targets, with the golden showing
  the result.
