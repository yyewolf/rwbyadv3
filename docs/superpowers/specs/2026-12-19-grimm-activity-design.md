# Grimm fights in the Activity: design

Date: 2026-12-19
Status: approved design, not built. Issue #128. Builds on the duel Activity
(`2026-12-14-duel-activity-design.md`) and the Grimm fights
(`2026-12-13-grimm-arenas-missions-design.md`).

## Intent

PvP duels play in the Activity; `/grimm fight` still plays in Discord messages with an ephemeral
move picker. Move solo Grimm fights onto the duel screen (clash reveal, victory takeover, sound),
the Grimm played by `ai.Greedy` as today.

## Goals

1. Solo Grimm fights play in the Activity on the duel screen, through the live hub.
2. Fights start from `/grimm fight` (launches the Activity) and from Home.
3. The Discord fight message and its picker are removed. One fight UI.
4. Fight rules, rewards, caps and persistence stay as they are.

## Non-goals

Spectating Grimm fights, AI difficulty, reward changes, arena fights (`PveKindArena` rows are
untouched), a Discord message on finish.

## Approach

The duel room only talks to the engine through `live.DuelSource`. A second implementation over
`pve.Engine` serves Grimm fights through the same room and the same protocol, so the screen
needs mode switches, not a new screen.

Rejected: Grimm fights as duels with an AI side (mixes two engines whose rewards, caps and
timeouts differ); a separate room and screen (two fight UIs).

## 1. Engine

- **`pve.StartSolo(ctx, playerID) (*models.PveFight, resumed bool, error)`**: returns the player's
  active solo fight when there is one (`resumed`), else picks a random Grimm and level and calls
  `Start` with `PveKindSolo`. `randomGrimm` and the level roll move from
  `internal/commands/grimm` into `pve` so both entry points share them.
- `Renderer`, `SetRenderer`, `update`, `ChooseRow`, `PickRow`, `FightEmbed` and the rest of
  `render.go` are removed with their tests. `Flee` and `TurnTimeout` no longer render anything.
  `SetMessage` and the `channel_id`/`message_id` columns stay (no migration); new fights leave
  them null.
- `Pick` takes the turn from the caller as today. The source passes the row's current turn.
- `TurnTimeout` stays 2 minutes with its auto pick and two-miss flee. No rulebook change.

## 2. Hub

- **`mode=grimm`** on `/apis/arena/ws`. It always opens the session player's own active solo
  fight (`OpenFight`); no `duel=` parameter. None, or no source configured, closes **4013
  `no_duel`**.
- The duel room is reused as is, built over whichever `DuelSource` the mode names. Rooms are keyed
  `grimm:<fight id>`, so they never collide with `duel:<id>`. `HubOptions` gains `Grimm
  DuelSource`, wired in `internal/app` next to `Duels`.
- **`live.NewGrimmSource(e *pve.Engine) DuelSource`**:
  - `Find`: the player's active solo fight; `duelID` is ignored.
  - `Side`: 0 for the fight's player, -1 for anyone else (never reached: `Find` only returns
    the caller's own fight).
  - `Version`: `turns:status:missed`.
  - `Messages`: the same `state`, `turn` and `end` JSON the duels produce. Side 1 is the Grimm
    snapshot; `locked` is always `[false,false]`; `watching` is 0; `status` maps `PveActive` to
    `active` and `PveFinished` to `finished`. `end.winner` is 0 on win, 1 on loss, -1 on draw;
    `end.reason` is the `PveResult` (`win`, `loss`, `draw`, `fled`). The recap reuses
    `duels.RecapOf` on the replayed log.
  - `Pick`: calls `Engine.Pick` with the current turn; errors go through the existing grimm
    friendly messages (moved next to the source). Reward lines from a finishing pick are kept
    in memory by fight id and put in that fight's `end.notes`; a fight finished by timeout or
    viewed after a restart has empty notes.
  - `ChannelDuels`: always empty.
- The `state`/`turn`/`end` builders in `internal/duels/view.go` are generalised to take fighter
  snapshots, choices and status instead of a `*models.Duel`, so both sources share them and the
  JSON shapes cannot drift.
- **Client message `{t:"flee"}`**, Grimm rooms only: calls `Engine.Flee`, then polls, so the
  `end` screen follows. Ignored in duel rooms.
- **State endpoint**: `stateResponse` gains `grimm: {id} | null` (the player's active solo fight)
  and `grimmRewardsLeft` (`MaxRewardsPerDay - GrimmRewardedToday`, floored at 0).

## 3. Discord

- `/grimm fight`: `pve.StartSolo`, then `activities.Launch` with **`LaunchGrimm = "grimm"`**
  (added to `GameLaunches`). A resumed fight launches the same way. Refusals stay ephemeral
  with the current copy.
- `/grimm status`: launches onto the active fight; no fight answers ephemerally as today.
- `/grimm flee`: unchanged.
- The Choose and Pick components and their routes are removed.

## 4. Activity

- **API**: `POST /apis/activity/grimm` (huma, in `web/activity/grimm.go`, shaped like
  `dungeon.go`): `pve.StartSolo`, answers `{id, resumed}`. Refusals: no selected card, card
  unavailable.
- **Launch**: `GameLaunch.kind` gains `'grimm'`; `launchView` returns `'grimm'` when the
  state's `grimm.id` matches. `landingView` order: launch, own duel, own Grimm fight, Home.
- **Home**:
  - Row "Your Grimm fight" with Resume while `grimm` is set.
  - Action **Fight a Grimm**, disabled without a selected card, with a badge of
    `grimmRewardsLeft`. At 0 the badge reads that fights still play without rewards.
  - Both go through `onGo({ kind: 'grimm' })`; the page calls the API, then opens the view.
- **Feed**: `netFeed(session, { mode: 'grimm' })`; the feed sends `flee()` as `{t:"flee"}`.
- **`Duel.svelte`** takes `kind: 'duel' | 'grimm'`. In Grimm mode:
  - Header label "Grimm fight", no watching count.
  - No "waiting for your opponent" line and no locked marker on the Grimm.
  - A Flee button (design core `Button`, secondary) with a confirm step; it is disabled while a
    reveal plays.
  - End copy: Victory, Defeat, Draw, Fled.
  - Reveal, victory takeover, sound and reduced motion behave as in duels.
- **Preview**: `/activity/duel-preview?scene=grimm` plays a canned Grimm fight (picks, a clash, a
  win with a rewards line), plus `scene=grimm-fled`.

## 5. Tests

- `pve`: `StartSolo` starts, resumes, refuses without a card (DB test).
- `live`: grimm source messages (Grimm on side 1, locked flags, status and winner mapping, notes
  kept after a finishing pick), version changes per turn and on flee; hub `mode=grimm` join,
  4013 without a fight, pick relayed, flee ends the room, `flee` ignored in duel rooms. `internal/duels/view_test.go` passes unchanged after the builder
  refactor, plus one test pinning a duel's `state` JSON bytes before and after it.
- `web/activity`: the start endpoint (start, resume, refusal).
- `www`: `launch.test.ts` for the grimm launch and landing order; the preview scenes rendered and
  screenshotted; `npm run check -w www`.
- Rulebook: unchanged. Any golden diff is a bug.

## Rollout

Fights active at deploy keep their old Discord message, which stops updating; the player resumes
with `/grimm status` or Home. Turn timeouts keep running, so abandoned fights still end.
