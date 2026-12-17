# EV upgrade in the Activity — design

Status: approved design (owner, 2026-12-17). Follows
`2026-12-17-ev-upgrade-design.md` (#134), which shipped the minigame as a chat
command (62f62fc). Everything that spec says about the sink, sessions and
anti-cheese still holds unless this document changes it.

## Why

The owner expected `/upgrade` to be an Activity screen with more explanation.
The chat version is two lines of numbers and two buttons: it never says what EV
is, why odds fall, or what a miss costs. The Activity can teach it (a first-time
tutorial), show what the money buys (stats now vs. if banked), and make the
push-your-luck moment feel like something (animation and sound). The owner also
wants EV gains to be random decimals, not +1 steps, so two lucky cards don't
land on the same number.

## Goals

- `/upgrade` is played only in the Activity, on a Forge screen with animation
  and sound.
- A first-time tutorial explains EV, pushes, misses and banking.
- EV is a decimal (two places), each hit adds a random amount, and the amount
  shrinks as the card's EV climbs.
- Maxing a card stays about as expensive as today (≈1.15M Ⱡ banking after every
  hit) — it is still the game's lien sink.

## Non-goals

- Buffs, Dust and shards (#139).
- New rendered sounds: reuse the shipped set; dedicated anvil/crack sounds are a
  later follow-up through `tools/sfx` (owner must audition).
- A chat fallback. The chat Push/Bank minigame is removed (owner decision).

## Anti-goals

- Any client-side roll or client-trusted outcome. The server rolls; the screen
  only animates what it was told.
- Weakening any existing anti-cheese rule (one open session per player, row
  locks, no refunds, owner-only, card unavailable/in open trade refused, price
  pinned by the EV shown).

## Approaches considered

1. **Request/response endpoints on the Activity API (chosen).** Same shape as
   Shop and Missions: the screen calls start/push/bank, the server's engine
   rolls, the screen animates the answer. The hammer starts swinging on click
   and lands when the answer arrives, so it feels instant.
2. **Live socket like Duel.** Nothing streams; one player clicks occasionally.
   Extra connection lifecycle for no gain.
3. **Client-side rolls for snappier animation.** Riggable from devtools; reopens
   every exploit. Rejected.

Animation direction: three playable mockups were shown (Forge, Odds dial, Dust
tower); the owner picked **Forge**.

## Rules: decimal EV

Stored as integer hundredths ("centi-EV") so comparisons, caps and price checks
are exact. Displayed with two decimals.

| Constant | Value |
|---|---|
| Cap | 15.00 EV (1500 centi) |
| Fee | `round10(5000 × 1.12^(EV))` Ⱡ, EV = card's current decimal EV |
| Hit chance | `0.55 × 0.7^push × (1 − 0.04 × EV)` (EV = card EV + unbanked) — unchanged |
| Gain per hit | `uniform(0.50, 2.00) × max(0.20, 1 − EV/20)` EV, rounded to 0.01, min 0.01, clipped at the cap |
| Idle auto-bank | 10 minutes — unchanged |

Tuning check (simulation, banking after every hit, EV 0 → 15): ≈1.16M Ⱡ; banking
after two hits ≈2.6M Ⱡ. A hit averages ≈1.25 EV on a fresh card and ≈0.37 EV
near the cap; the entry fee runs 5,000 → ≈27,000 Ⱡ. These numbers are pinned in
`internal/upgrade/testdata/rules.golden`.

Card Value stays `IV + EV` (may exceed 100%), now with decimal EV. Existing
cards migrate `EV n` → `n.00`. Open sessions at migration time convert the same
way.

## Server

- `internal/upgrade`: rules on centi-EV (`Fee`, `HitChance`, `Gain`), the engine
  as today but adding a rolled gain per hit; `Outcome` reports the gain of the
  push (`Gained`) so the screen can float "+0.84". `StartAt` takes the expected
  centi-EV (price pin). The idle auto-bank worker is registered by the app (or
  the Activity handler), no longer by the removed chat command.
- Models: `Card.EffortValue` becomes centi-EV (`effort_value` column holds
  hundredths after migration ×100), with `Card.EV() float64`. Session
  `StartEV`/`Unbanked` become centi too. `EffectiveIV()` = IV + EV().
- Activity API (`web/activity/upgrade.go`, authed like Shop):
  - `GET  /apis/activity/upgrade/{card_id}` → card (name, rarity, IV, EV, art
    the Collection already uses), cap, fee, first-push odds, stats now, the
    player's open session (any card) with unbanked / pushes / next odds /
    expires-at and stats if banked, and liens balance.
  - `POST /apis/activity/upgrade/{card_id}/start` `{ev_centi}` → session state.
  - `POST /apis/activity/upgrade/session/{id}/push` → step (hit/miss/capped/
    expired), gained, lost, new state.
  - `POST /apis/activity/upgrade/session/{id}/bank` → banked, new card EV.
  - Engine errors map to 4xx with a player-facing message (same copy as the
    chat refusals today).
- Launch: new kind `upgrade` with `GameID` = card id, added to the kinds the
  launch endpoint answers. `/upgrade card:X` and `/info`'s Upgrade button
  launch the Activity on that card (`activities.Launch`). A card that isn't the
  caller's gets the existing ephemeral refusal instead of a launch.
- Removed: the chat Push/Bank/Start/Confirm button routes and their render
  views. `/upgrade` stays as a slash command (it launches).
- Display: EV shows as `EV +6.43` in `/info`, `/compare`, inventory lines, the
  site and the Activity (views/JSON carry the decimal).

## Activity: the Forge screen

Uses the shared `Screen.svelte` layout (title, `?` and Back top-right).

```
┌──────────────────────────────────────────── ? ─ Back ┐
│  Ruby Rose · Value 82.40% · EV 6.20 / 15             │
│            ● ● ●        ← unbanked embers            │
│     🔨     [ card ]                                   │
│          ▀▀▀anvil▀▀▀                                 │
│  Unbanked +2.31   ·   Next push: 21%   · auto 9:12   │
│  Stats now → if banked:  ATK 412 → 421 · HP …        │
│  [ Push ]                   [ Bank +2.31 ]           │
└──────────────────────────────────────────────────────┘
```

- No session: one button "Start · 7,200 Ⱡ", first-push odds and the fee
  explained in one line; disabled with a reason when broke, maxed, or the card
  is unavailable. If the player has an open session on another card, the screen
  says so and offers to go to it.
- Strike: on Push the hammer swings immediately; when the answer arrives it
  lands. Hit → sparks, "+0.84" floats up, an ember joins the pile, card glows.
  Miss → card shakes and glows red, embers fall, "MISS". Bank → embers sink into
  the card, glow. Capped hit auto-banks with the bank animation. Expired → plain
  message, state refreshes.
- Stats preview line: current stats vs. stats with the unbanked pile banked
  (server computes both with the real formula).
- Idle countdown to auto-bank, from the session's expires-at.
- Entry points: launch from `/upgrade` / `/info`; an Upgrade button in
  Collection's card panel (own cards); the screen's Back goes Home.
- Respect reduced-motion: shorter, non-shaking animation.

### Sounds (existing ids)

| Moment | Sound |
|---|---|
| Start (fee paid) | `coins` |
| Hammer lands | `clash` |
| Hit | `accent-rare`; `accent-legendary` when the gain is in the top quarter of its range |
| Miss | `hurt` then `down` |
| Bank | `jingle` |

Loads the `combat` and `boxes` groups; honours the existing mute setting.

### Tutorial

Shown the first time the Forge opens on a device, replayable from `?`.
Remembered in localStorage (`rwby.coach.forge.v1`), like the arena coach — the
owner accepted per-device. Steps:

1. "EV is extra Value you forge into a card, up to +15. It can push a card past
   100%."
2. "Pay the entry fee, then Push. Each hit adds EV to your pile — less the
   stronger the card already is."
3. "Every push is riskier than the last. Miss, and the pile and the fee are
   gone."
4. "Bank to keep the pile. Stronger cards cost more to forge."

## Left to the builder

Exact animation timings and easing, ember/spark drawing (CSS/DOM or canvas),
the precise HTTP paths' naming within the Activity API's conventions, error
copy wording beyond the existing refusals, and how the Collection button is
laid out in the existing panel.
