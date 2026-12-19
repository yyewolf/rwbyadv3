# Live trade inbox Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The Activity's trade inbox refreshes itself while it is on screen: a poll every 30 s, paused on hidden tabs and on other screens, silent on failure.

**Architecture:** A small dependency free poller (`startPoll`) owns the loop, the visibility gate and the wake on tab return. `Trades.svelte` owns what a poll means: fetch the inbox, apply it only if the user is still on the inbox screen, stay silent on errors. The server does not change; the dev preview gains a scene where an offer arrives mid session.

**Tech Stack:** SvelteKit 5 runes, vitest, `@rwby/design-core`.

**Spec:** `docs/superpowers/specs/2026-12-19-trade-inbox-live-design.md`

## Global Constraints

- www only: `npm run test -w www`, `npm run check -w www`, `npx prettier --write` on every touched file (CI enforces prettier).
- UI uses `--ra-*` tokens only; the preview renders nothing in a production build (`{#if dev}`).
- No em or en dashes in copy, comments or docs. Conventional lowercase commits (`feat(trades): ...`).
- Small feature: lands directly on main, one commit per task, pushed.
- Server untouched: no Go changes, no migration, rulebook goldens untouched.

## Review Focus

1. Two polls must never overlap: the loop schedules the next round only after the current one finishes, and `wake` while a round is in flight starts nothing extra. Task 1 (`TestPollWakeDoesNotStackRounds`).
2. An answer that lands after the user opened an offer must not touch the screen: the tick drops it by checking `screen.kind` after the await. The poller's own part (skip rounds while inactive) is `TestPollSkipsInactiveScreens`; the drop itself is component code, pinned by the whole scene QA in Task 2 and the branch review.
3. A hidden tab polls nothing and still catches up when it shows again: `TestPollSkipsHiddenTabsThenWakes`. The `visibilitychange` listener is the caller's, exercised in the preview.
4. A network failure mid poll must not kill the loop, and the screen must keep the old list: `TestPollSurvivesAThrownTick` plus the tick's silent error handling (component, branch review).
5. The preview scene must render nothing in a production build: it sits inside the route's existing `{#if dev}`. Checked in Task 2's step.

---

### Task 1: The poller and the inbox wiring

**Files:**
- Create: `www/src/lib/trade/poll.ts`, `www/src/lib/trade/poll.test.ts`
- Modify: `www/src/lib/trade/Trades.svelte`

**Interfaces:**
- Produces, in `poll.ts`:
  - `type PollOptions = { intervalMs?: number; active?: () => boolean; visible?: () => boolean }`
  - `type Poll = { wake(): void; stop(): void }`
  - `function startPoll(tick: () => unknown, options?: PollOptions): Poll`
  - Defaults: `intervalMs` 30000, `active` `() => true`, `visible` `() => typeof document === 'undefined' || !document.hidden`.
  - Semantics: the first round comes after `intervalMs`, not at once (the caller loads on mount). A round runs only when `active()` and `visible()`; a skipped round is not fetched, and the loop keeps scheduling. The next round is scheduled only after the current one finishes; a tick that throws is swallowed. `wake()` runs one round now unless one is in flight. `stop()` ends everything.
- Consumes: `getInbox()` from `./api`, the `screen` and `inbox` state in `Trades.svelte`.

- [ ] **Step 1: Failing tests** in `poll.test.ts` (`vi.useFakeTimers` in `beforeEach`, real timers in `afterEach`, `vi.advanceTimersByTimeAsync` to drive rounds):
  - `TestPollTicksEveryInterval`: interval 100, two advances, two calls.
  - `TestPollSkipsInactiveScreens`: `active` false, three advances, zero calls; flip `active` true, `wake()`, one call.
  - `TestPollSkipsHiddenTabsThenWakes`: `visible` false, three advances, zero calls; flip `visible` true, `wake()`, one call, and the loop continues on the next advance.
  - `TestPollSurvivesAThrownTick`: tick throws on the first call, works after; two advances, two calls.
  - `TestPollWakeDoesNotStackRounds`: a tick whose promise the test holds; advance to start a round, `wake()` mid flight; resolve; exactly one call started, and the loop schedules the next (one more call after a further advance).
  - `TestPollStops`: `stop()`, advance an hour, `wake()`, zero calls.
  Run: `npm run test -w www`. Expected: FAIL (module missing).
- [ ] **Step 2: Implement** `startPoll` in `poll.ts` per the semantics above. A single `timer` handle and a `running` flag; `run()` clears the timer, checks the gates, awaits the tick in a try and catch, and reschedules only if not stopped.
- [ ] **Step 3: Wire it into `Trades.svelte`.** New prop `pollMs?: number` (default 30000, the dev preview shortens it). `pollInbox()`: fetch, return on `!res.ok` or `screen.kind !== 'inbox'`, else set `inbox` and `liens`. Merge into the existing `onMount`, which becomes non async so it can return a cleanup: keep the current loads in an inner async IIFE, then `startPoll(pollInbox, { intervalMs: pollMs, active: () => screen.kind === 'inbox' })`, a `visibilitychange` listener that calls `poll.wake()` when `!document.hidden`, and a cleanup that stops the poll and removes the listener. The existing `loadInbox` and its error display stay untouched.
- [ ] **Step 4: Verify** `npm run test -w www` and `npm run check -w www`: PASS. Prettier the touched files.
- [ ] **Step 5: Commit** `feat(trades): the inbox refreshes itself while it is on screen`.

### Task 2: The preview scene and QA

**Files:**
- Modify: `www/src/routes/activity/trade-preview/+page.svelte`

**Interfaces:**
- Consumes: Task 1's `pollMs` prop and the mock fetch the page already installs.
- Produces: scenario `?s=live`: the base inbox, and after about 5 s of wall clock a third pending offer (`r3`, from Yang) at the top of `received`. `props.live = { pollMs: 1500 }`.

- [ ] **Step 1: Implement.** Add `r3` to the offers map (pending, from Yang, one card and some Liens each way, not in the base inbox). In the inbox branch of the mock fetch, return `[offers.r3, offers.r1, offers.r2]` once `Date.now() - start` passes 5000, where `start` is captured at setup; before that, the base list.
- [ ] **Step 2: Render.** `npm run dev -w www -- --port 5199 --strictPort --host 0.0.0.0`; screenshot `/activity/trade-preview?s=live` right after load and again after about 7 s, at 390 and 1280 px wide. Check with vision: the Received count steps 2 to 3 and the Yang row appears at the top, no layout break; `?s=inbox` is unchanged.
- [ ] **Step 3: Verify** `npm run test -w www`, `npm run check -w www`: PASS. Prettier.
- [ ] **Step 4: Commit** `feat(trades): a preview scene where an offer arrives mid session`.

### Final

- [ ] `npm run test -w www`, `npm run check -w www`, prettier clean on touched files. No Go or rulebook changes to check.
- [ ] Serve the preview on the Tailscale address for the owner.
