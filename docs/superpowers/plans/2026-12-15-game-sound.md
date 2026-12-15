# Game sound Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the duel's synthesized beeps with recorded, owner-approved sounds for pack opening, combat (dungeon and arena), the dungeon and the duel. Make pack opening look and sound the same until the card is visible.

**Architecture:**
- An offline Python pipeline in `tools/sfx/` renders every sound from CC0 packs, VSCO-2 CE and Monsters SFX Vol.1.
- Only owner-approved sounds are written, with content-hashed names, into a **private** submodule at `media/sfx/`.
- The Go binary embeds that submodule and serves it at `/cdn/sfx/`.
- A small Web Audio module, `www/src/lib/sound/`, loads `index.json` and plays variants with jitter and voice limits. Every Activity view calls it.

**Tech Stack:** Python 3 (numpy 2.5, scipy 1.18), ffmpeg 9, pytest · Go `embed` + `net/http` · SvelteKit 5, TypeScript, vitest.

**Spec:** `docs/superpowers/specs/2026-12-15-game-sound-design.md`

## Global Constraints

- **Anti-goal:** no sound or animation may tell the rarity before the card is visible.
- **Licence:** no Monsters SFX Vol.1 file, and no file rendered from any source, goes into `yyewolf/rwbyadv3` or `yyewolf/rwbyadv3-data`. Rendered files go only to `media/sfx/` (the private submodule). Sources and caches stay under `$SFX_CACHE` (default `~/.cache/rwbyadv3-sfx`), outside git.
- **Loudness:**
  - Targets: ui −24, combat −20, Grimm voices −21, jingle −17, accents −19, fire loop −32 LUFS.
  - True peak −1.5 dBTP for all.
- **Output format:**
  - MP3 at 44.1 kHz.
  - One-shots mono at 96 kbps; jingle, victory and loops stereo at 160 kbps.
- **Size:** the whole set stays ≤ 4 MB.
- **Runtime:**
  - Mute key `rwby.sound.muted`, migrated once from `rwby.duel.muted`.
  - Jitter: ±3 % rate and ±1.5 dB gain.
  - Voice limits: at most 4 voices per id, ≥ 40 ms between starts of one id.
  - A missing or broken file is silent; it never throws into a view.
- **Trades get no sound.** No music, no volume sliders.
- **Commits:**
  - No `Co-Authored-By` or other trailers.
  - Conventional prefix (`feat(www):`, `feat(sfx):`, `chore(sfx):`).
- **Scratchpad:** the brainstorming workspace was copied to `~/.cache/rwbyadv3-sfx/` on 2026-12-15:
  - `tools/`: the brainstorming scripts
  - `oga/dl`, `oga/dlj`: the downloaded packs, extracted under `_x/`
  - `oga/files.txt`: pack|slug|licence|urls
  - `vsco/`, `vsco_want.txt`
  - `monsters_dl/`: Monsters SFX Vol.1, extracted

## Sound ids (shared by every task)

| Group | Ids |
|---|---|
| `boxes` | `pack-open`, `paper-rustle`, `card-place`, `card-flick`, `jingle`, `accent-rare`, `accent-very-rare`, `accent-legendary`, `accent-collector` |
| `ui` | `click`, `card-flip` |
| `combat` | `slash`, `hit`, `hurt`, `roll`, `sem`, `heal`, `down`, `boom`, `clash`, `snarl`, `grimm-death`, `boss-enter`, `coins`, `chips`, `victory`, `defeat` |
| `dungeon` | `fire-loop`, `step`, `door`, `latch`, `creak`, `ambrosius` |

- `ambrosius` stays unrendered until the owner picks it at audition; the runtime treats it like any missing id.
- Box pickups in the dungeon use `chips`: the game has no Dust pickup, so this is my call.

**`media/sfx/index.json`** (written by the pipeline, read by the client):

```json
{ "v": 1, "sounds": { "jingle": { "g": "boxes", "f": ["boxes/jingle-1.3fa9c2d1.mp3"] } } }
```

## Review Focus

1. **Stale cache.** A re-rendered sound must reach players. Every file name carries a content hash; `index.json` is served `Cache-Control: no-cache`; everything else is cached for a year. Test: Task 4.
2. **No access to the private submodule** (fork, fresh clone, CI without the token). `go build` and `go test ./...` must still pass, `/cdn/sfx/index.json` returns 404, and the client stays silent without errors. Tests: Task 4 (Go) and Task 5 (client: a failed index fetch).
3. **A 60 fps event stream.** Ten `hit` events in one snapshot must not machine-gun. At most 4 voices and 40 ms apart. Test: Task 5.
4. **A view left mid-sound.** Leaving the boxes view during the jingle, or the dungeon with the fire loop running, stops them. Tests: Task 5 (`stopAll` on a group). Check by eye in Task 9.
5. **Rarity leaking early.** The flash and rays use `--tc`, every pull uses one timeline, the batch flips in draw order, and the accent waits for the final chord. Tests: Task 7 (accent timing and draw order).

---

### Task 1: Move the brainstorming scripts into the repo

**Files:**
- Create: `tools/sfx/brainstorm/` (verbatim copies of `sampler.py`, `compose.py`, `stacks.py`, `tiers.py`, `build_audition.py` from `~/.cache/rwbyadv3-sfx/tools/`)
- Create: `tools/sfx/README.md`
- Modify: `.gitignore`

- [ ] **Step 1:** Copy the five scripts verbatim. In the README, say they are the reference the pipeline was built from, that the chosen jingle is `STACKS['brass']`, and that the VSCO samples need `octave_fix=1` (all but the harp).
- [ ] **Step 2:** Add `tools/sfx/**/__pycache__/` and `tools/sfx/.out/` to `.gitignore`.
- [ ] **Step 3:** Commit: `chore(sfx): keep the sound brainstorming scripts`.

### Task 2: Pipeline core: fetch, render, index, approvals

**Files:**
- Create:
  - `tools/sfx/sources.json` (every kept pack: slug, licence, URLs, archive names; the VSCO files from `vsco_want.txt` pinned to a commit of `sgossner/VSCO-2-CE`; the win-jingle)
  - `tools/sfx/fetch.py`
  - `tools/sfx/sampler.py` (tidied: `load`, `Instrument`, `Mix`, `room`)
  - `tools/sfx/render.py`
  - `tools/sfx/recipes/__init__.py`
  - `tools/sfx/recipes/boxes.py` (jingle + accents only, for now)
  - `tools/sfx/approved.json`
  - `tools/sfx/requirements.txt`
- Test: `tools/sfx/test_render.py`
- Modify: `Taskfile.yml` (`sfx:fetch`, `sfx`, `sfx:audition`)

**Interfaces:**
- **Produces:**
  - `Recipe(id: str, group: str, kind: 'ui'|'combat'|'grimm'|'jingle'|'accent'|'loop', variants: int, stereo: bool, build: Callable[[int], np.ndarray])`. `build(seed)` returns float32 (n, 2) at 44.1 kHz.
  - `RECIPES: list[Recipe]` in `recipes/__init__.py`, which gathers each group module's `RECIPES`.
  - `render.py` CLI:
    - `render.py stage`: every recipe → `$SFX_CACHE/stage/<group>/<id>-<n>.mp3` plus `stage/meta.json`.
    - `render.py publish <out_dir>`: approved ids only → `<out_dir>/<group>/<id>-<n>.<hash8>.mp3` plus `<out_dir>/index.json`. Old files for an id are removed first.
  - `approved.json`: `{"<id>": true}`.
  - `fetch.py`: idempotent; downloads into `$SFX_CACHE/src/` and extracts zip and 7z. Monsters SFX Vol.1 can't be downloaded: `fetch.py` checks for `$SFX_CACHE/src/monsters/` and, if it's missing, prints where to put the owner's `.rar` contents.

- [ ] **Step 1: Write the failing tests** in `test_render.py`, with a fake recipe (a 0.3 s 440 Hz sine burst; this is test data, not a shipped sound) and a tmp `SFX_CACHE`:
  - `test_publish_writes_only_approved`: two recipes, one approved → only its files and its `index.json` entry.
  - `test_index_shape`: `index["v"] == 1`; `index["sounds"]["x"] == {"g": "boxes", "f": [...]}` with `len(f) == variants`.
  - `test_names_carry_content_hash`: file name matches `r"^x-\d+\.[0-9a-f]{8}\.mp3$"`. Re-publishing the same render gives the same names; changing the recipe changes them.
  - `test_republish_removes_stale`: old hashed files for an id are gone after a re-publish.
  - `test_loudness_targets`: the staged file of a `combat` recipe measures −20 ± 1 LUFS and its true peak is ≤ −1.5 dBTP (parse `ffmpeg -af ebur128=peak=true`).
- [ ] **Step 2:** Run `python3 -I -m pytest tools/sfx -q`. Expected: FAIL (`render` has no attribute ...).
- [ ] **Step 3:** Implement `fetch.py`, `sampler.py` and `render.py`:
  - Loudness uses two passes of `ffmpeg loudnorm` to the kind's target from Global Constraints.
  - Encoding uses `libmp3lame` at the bitrates from Global Constraints.
  - The hash is the first 8 hex characters of the sha256 of the MP3 bytes.
- [ ] **Step 4:** Port the jingle and the accents into `recipes/boxes.py`:
  - `jingle`: `stacks.render` with `STACKS['brass']`, but **without** the pack-open and card-place sounds (those play separately at runtime). Variants: 3 seeds.
  - `accent-*`: VSCO horn staccato and cello pizz, `octave_fix=1`, B♭ major (cello root 46, horn 58/62/65), each in the shared room.
    - `rare`: one horn note.
    - `very-rare`: horn dyad.
    - `legendary`: horn triad + cello root.
    - `collector`: legendary plus one bright extra. Not the harp, not a ding: try a high horn note (70) or a string harmonic.
  - The accent starts at its own t=0. The runtime places it on the final chord (Task 7).
- [ ] **Step 5:** Run `python3 -I tools/sfx/fetch.py && python3 -I -m pytest tools/sfx -q`. Expected: PASS.
- [ ] **Step 6:** Commit: `feat(sfx): render pipeline with approvals and hashed output`.

### Task 3: Recipes for every group, and the audition page

**Files:**
- Create:
  - `tools/sfx/recipes/ui.py`
  - `tools/sfx/recipes/combat.py`
  - `tools/sfx/recipes/dungeon.py`
  - `tools/sfx/audition.py`
  - `tools/sfx/CREDITS.md`
- Modify: `tools/sfx/recipes/boxes.py` (pack-open, paper-rustle, card-place, card-flick)

**Interfaces:**
- **Consumes:** `Recipe` and `RECIPES` (Task 2).
- **Produces:**
  - A recipe for every id in the table above except `ambrosius`.
  - `audition.py`: builds `$SFX_CACHE/stage/index.html` from `stage/meta.json`, then serves it with `python3 -m http.server` on the address in `$SFX_BIND` (default `127.0.0.1:8765`).
  - The page has a ★ / ✗ / ? mark per id, the same localStorage behaviour as `brainstorm/build_audition.py`, and a "Copy for Claude" export of a ready `approved.json`. Keep the textarea fallback: the page is served over plain http.

- [ ] **Step 1:** Write the recipes from the spec tables (Combat, Dungeon only, Duel and arena). Rules for every combat recipe:
  - The clips are the ones the owner kept: packs in the spec's Sources table; Grimm voices only from `Monster_Growl*`, `Monster_LongGrowl*`, `Monster_FrothyGrowl`, `Leviathan_Growl*`.
  - 3–5 variants, each a different clip or clip combination, not just a different seed.
  - Other sounds:
    - `victory` is the brass stack from its B♭ chord (step 20) to the end of the tail.
    - `defeat` is `down` plus a low `Monster_LongGrowl`, pitched down.
    - `fire-loop` is ≥ 8 s with an equal-power crossfade at the loop point.
- [ ] **Step 2:** Run `python3 -I tools/sfx/render.py stage`, then check:
  - every id staged
  - the total MP3 size under 4 MB: `du -sh $SFX_CACHE/stage`
  - each kind within ±1 LU of its target
- [ ] **Step 3:** Commit: `feat(sfx): recipes for boxes, ui, combat and dungeon; audition page`.
- [ ] **Step 4 (owner gate):** Serve the audition page on the Tailscale address (`SFX_BIND=100.79.30.125:8765 task sfx:audition`) and hand it to the owner.
  - Ask especially for heal, victory and defeat, and the Ambrosius pick.
  - Rework ✗ and ? ids and re-stage until each is ★.
  - Paste the owner's export into `approved.json`.
  - Commit: `chore(sfx): owner approvals`.

### Task 4: Private hosting: submodule, embed, `/cdn/sfx/`

**Files:**
- Create:
  - `media/README.md` (public: what `media/sfx` is and why it's private)
  - submodule `media/sfx` → `https://github.com/yyewolf/rwbyadv3-sfx.git` (**private**)
  - `web/cdn/sfx_test.go`
- Modify:
  - `fs.go`: add `//go:embed media` → `var mediaFS embed.FS` and `func GetMediaFS() embed.FS`
  - `web/cdn/handler.go`
  - `.github/workflows/ci.yaml` and `.github/workflows/publish.yaml`: each recursive checkout gets `token: ${{ secrets.SUBMODULES_TOKEN }}`
  - `Taskfile.yml`: `sfx` runs `render.py publish media/sfx`

**Interfaces:**
- **Produces:** `GET /cdn/sfx/<path>` serves `media/sfx/<path>`.
  - `index.json` → `Cache-Control: no-cache`.
  - Anything else → the existing `Cached` (one year).
  - A missing file → 404.

- [ ] **Step 0 (owner, outward-facing):**
  - Confirm, then run `gh repo create yyewolf/rwbyadv3-sfx --private`.
  - The owner creates a fine-grained token with read access to `rwbyadv3-sfx` and stores it as the `SUBMODULES_TOKEN` secret.
- [ ] **Step 1: Write the failing tests** in `web/cdn/sfx_test.go`. Build the handler over an `fstest.MapFS` passed to a new `newSfxHandler(fsys fs.FS) http.Handler`:
  - `TestSfxIndexIsNotCached`: GET `index.json` → 200, `Cache-Control: no-cache`.
  - `TestSfxFileIsCachedForAYear`: GET `boxes/jingle-1.abcdef12.mp3` → 200, `public, max-age=31536000`, `Content-Type: audio/mpeg`.
  - `TestSfxMissingIs404`: with an empty `MapFS`, `index.json` → 404.
- [ ] **Step 2:** Run `GOTMPDIR=$HOME/.cache/gotmp go test ./web/cdn/ -run Sfx`. Expected: FAIL (undefined `newSfxHandler`).
- [ ] **Step 3:** Implement:
  - `newSfxHandler(fsys fs.FS) http.Handler`.
  - In `NewCDNHandler`: `fs.Sub(rwbyadv3.GetMediaFS(), "media/sfx")` → `mux.Handle("GET "+prefix+"/sfx/", http.StripPrefix(prefix+"/sfx", newSfxHandler(sub)))`.
- [ ] **Step 4:** Run `go test ./web/cdn/ ./` and `go build ./...` **twice**: once with `media/sfx` checked out, once with it deinitialised (`git submodule deinit media/sfx`). Expected: both PASS; this is Review Focus 2.
- [ ] **Step 5:** Run `task sfx` to publish the approved set, then commit and push it inside `media/sfx`.
- [ ] **Step 6:** Commit the submodule pointer and code: `feat(cdn): serve the private sound set at /cdn/sfx`.

### Task 5: Runtime sound module

**Files:**
- Create:
  - `www/src/lib/sound/index.ts`
  - `www/src/lib/sound/ids.ts`
  - `www/src/lib/sound/MuteButton.svelte`
- Test: `www/src/lib/sound/index.test.ts`

**Interfaces:**
- **Produces** (`index.ts`):
  - `type SoundId` (union of every id in the table) and `type Group = 'boxes' | 'ui' | 'combat' | 'dungeon'`, both from `ids.ts`.
  - `unlock(): void`: same contract as `duel/sound.ts`.
  - Mute:
    - `isMuted(): boolean`, `setMuted(m: boolean): void`, `onMutedChange(fn): () => void`.
    - Key `rwby.sound.muted`. On first read, if it's unset, copy `rwby.duel.muted`.
  - `load(...groups: Group[]): Promise<void>`:
    - Fetches `/cdn/sfx/index.json` once.
    - Decodes each file of the listed groups into a cache.
    - Never rejects.
  - `play(id: SoundId, opts?: { delay?: number; gain?: number }): void`:
    - `delay` is in seconds and scheduled with `start(ctx.currentTime + delay)`.
    - Picks a variant other than the last one.
    - Rate jitter ±3 %; gain jitter ±1.5 dB, times `opts.gain`.
    - Skips the call when muted, locked or not loaded.
  - `stop(id: SoundId, fadeMs = 150): void`, `loop(id: SoundId, fadeMs = 400): void`, `stopGroup(g: Group, fadeMs = 150): void`.
  - Voice limits: at most 4 live voices per id, ≥ 40 ms between starts of one id.
    - A per-id override table in `ids.ts`: `snarl` 2 voices / 300 ms; `boss-enter` and `jingle` 1 voice.
  - `MuteButton.svelte`: the duel's current mute button markup and behaviour, moved here.
- **Testable core:** export `pickVariant(n: number, last: number, rand: () => number): number` and `class Limiter { allow(id: string, nowMs: number): boolean; ended(id: string): void }` so the tests need no AudioContext.

- [ ] **Step 1: Write the failing tests:**
  - `pickVariant never repeats`: n=3, last=1, every rand value → result ≠ 1. With n=1, it returns 0.
  - `Limiter allows 4 voices then refuses`: five `allow('hit', t)` calls spaced 50 ms apart → `[true, true, true, true, false]`. After `ended('hit')`, the next one is allowed.
  - `Limiter enforces the gap`: `allow('hit', 0)` → true, `allow('hit', 39)` → false, `allow('hit', 40)` → true.
  - `snarl override`: `allow('snarl', 0)` → true, `allow('snarl', 299)` → false.
  - `mute migration`: with `rwby.duel.muted = '1'` and no `rwby.sound.muted`, `isMuted()` → true, and `rwby.sound.muted` is now `'1'`.
  - `load never rejects`: with `fetch` stubbed to reject, `await load('boxes')` resolves, and `play('jingle')` doesn't throw.
- [ ] **Step 2:** Run `npm test -w www -- sound`. Expected: FAIL.
- [ ] **Step 3:** Implement `index.ts`, `ids.ts` and `MuteButton.svelte`.
- [ ] **Step 4:** Run `npm test -w www -- sound && npm run check -w www`. Expected: PASS, 0 errors.
- [ ] **Step 5:** Commit: `feat(www): shared sound module with variants and voice limits`.

### Task 6: Move the duel onto the module

**Files:**
- Modify: `www/src/lib/duel/Duel.svelte`
- Delete: `www/src/lib/duel/sound.ts`

**Interfaces:** Consumes `unlock`, `play`, `load`, `MuteButton` (Task 5).

- [ ] **Step 1:** Map the old effects to the new ids, and call `load('ui', 'combat')` on mount:

  | Old | New |
  |---|---|
  | `click` | `click` |
  | `reveal` | `card-flip` |
  | `hit` | `hit` |
  | `clash` | `clash` |
  | `semblance` | `sem` |
  | `ko` | `down` |
  | `victory` | `victory` |
  | `defeat` | `defeat` |
- [ ] **Step 2:** Replace the duel's mute button with `MuteButton`.
- [ ] **Step 3:** Run `npm test -w www && npm run check -w www`. Expected: PASS, and `grep -rn "duel/sound" www/src` prints nothing.
- [ ] **Step 4:** Commit: `feat(www): the duel plays the recorded sound set`.

### Task 7: Pack opening: one timeline, box colours, sound

**Files:**
- Modify:
  - `www/src/lib/boxes/order.ts`, `order.test.ts`
  - `Reveal.svelte`, `Batch.svelte`, `Boxes.svelte`
- Create: `www/src/lib/boxes/timing.ts`

**Interfaces:**
- **Consumes:** `load`, `play`, `stop`, `stopGroup`, `MuteButton` (Task 5).
- **Produces:**
  - In `order.ts`: `accentFor(rarity: number): SoundId | null` and `bestOf(cards: OpenedCard[]): OpenedCard | undefined`.
  - In `timing.ts`:
    - `CARD_AT_MS = 1400`, `DONE_AT_MS = 2000`.
    - `ACCENT_AFTER_JINGLE_S = 1.42`: the B♭ chord, measured in the rendered jingle (20 steps of 0.07 s after its first note).
    - `FLIP_STEP_MS = 180`.
    - `flipDelays(n: number): number[]`.

- [ ] **Step 1: Write the failing tests** in `order.test.ts`. Delete the `revealLength` and `pauses` tests.
  - `accentFor`: 0 → null, 1 → null, 2 → `'accent-rare'`, 3 → `'accent-very-rare'`, 4 → `'accent-legendary'`, 5 → `'accent-collector'`.
  - `bestOf`: returns `sortByRarity(cards)[0]`; `[]` → `undefined`.
  - `flipDelays(4)` → `[0, 180, 360, 540]`: draw order, no pauses, whatever the rarities.
- [ ] **Step 2:** Run `npm test -w www -- boxes`. Expected: FAIL.
- [ ] **Step 3:** Implement. Remove `revealLength`, `pauses`, `SHORT`, the skip prop, `onToggleSkip`, the toggle button and the `skipAnimations` session flag.
  - **Reveal timeline:**
    - Always `CARD_AT_MS` / `DONE_AT_MS`.
    - `.flash` and `.rays` use `var(--tc)`; the card frame and label keep `--rc`.
    - Reduced motion: no shake, flash, rays or flip. The phase timers are unchanged, so the card simply appears at `CARD_AT_MS`.
  - **Reveal sound:**
    - On mount: `pack-open`, then `paper-rustle` at `delay 0.15`.
    - At `CARD_AT_MS`: `card-place` and `jingle`. If `accentFor(card.rarity)` isn't null, play it with `delay: ACCENT_AFTER_JINGLE_S`.
    - "Next box" and unmount: `stopGroup('boxes', 150)`.
  - **Batch:**
    - Flip in `opened.cards` order with `flipDelays`.
    - After the last flip (+350 ms), the grid re-orders with `sortByRarity` (Svelte `animate:flip`). Then the summary shows and the best card glows; `best` isn't computed before that.
    - Sound:
      - `pack-open` once.
      - `jingle` at the first flip.
      - `card-flick` per flip, with `delay` = its flip time.
      - The best card's accent when the summary shows.
    - Reduced motion: no flips; the grid shows in draw order, then sorts at the same moment. Same sounds.
  - **Boxes.svelte:** `load('boxes', 'ui')` on mount, and `MuteButton` in the header.
- [ ] **Step 4:** Run `npm test -w www && npm run check -w www`. Expected: PASS. Then `grep -rn "skip\|revealLength\|pauses" www/src/lib/boxes` prints nothing.
- [ ] **Step 5:** Commit: `feat(www): packs look and sound the same until the card shows`.

### Task 8: Combat sound for arena and dungeon

**Files:**
- Create: `www/src/lib/sound/combat.ts`
- Test: `www/src/lib/sound/combat.test.ts`
- Modify: `www/src/lib/arena/Arena.svelte`, `www/src/lib/dungeon/Dungeon.svelte`

**Interfaces:**
- **Produces:**
  - `eventSound(k: string, mine: boolean): SoundId | null`.
  - `class NewIds { fresh(ids: number[]): number[] }`: returns the ids it hasn't seen before. It forgets ids missing from the latest call, so an id that comes back counts as new.

- [ ] **Step 1: Write the failing tests:**
  - `eventSound`:
    - Pass-through: `hit`, `hurt`, `heal`, `down`, `boom`, `sem` → the same id.
    - `slash`, `roll`: with `mine=true` → null (the local input already played them); with `mine=false` → the same id.
    - `clear` → `'latch'`; `pick` → null (handled by the pickup diff); anything unknown → null.
  - `NewIds`: `fresh([1,2])` → `[1,2]`; `fresh([2,3])` → `[3]`; `fresh([1])` → `[1]`.
- [ ] **Step 2:** Run `npm test -w www -- combat`. Expected: FAIL.
- [ ] **Step 3:** Implement `combat.ts`, then wire it:
  - **Both views:**
    - On mount: `load('combat', 'ui')`.
    - In `onEvent`: `play(eventSound(...))` when not null.
    - On the local slash and roll (where the local `fx.push` happens): `play('slash')` and `play('roll')`.
    - Each new telegraph id → `play('snarl')`.
    - `MuteButton` in the HUD.
  - **Arena:**
    - The first snapshot after the welcome → `play('boss-enter')`.
    - `onEnd`: `play(m.won ? 'victory' : 'defeat')`.
  - **Dungeon:**
    - An enemy id that leaves `enemies` while the room is unchanged → `play('grimm-death')`.
    - In `updateLoot`: a taken `liens` → `coins`; a taken `box:*` → `chips`.
    - Entering a room whose map role is `boss` → `boss-enter`.
    - `onEnd` same as the arena.
- [ ] **Step 4:** Run `npm test -w www && npm run check -w www`. Expected: PASS.
- [ ] **Step 5:** Commit: `feat(www): combat sound in the arena and the dungeon`.

### Task 9: Dungeon atmosphere, and a real run

**Files:**
- Modify: `www/src/lib/dungeon/Dungeon.svelte`

**Interfaces:** Consumes `load`, `play`, `loop`, `stop` (Task 5) and `NewIds` (Task 8).

- [ ] **Step 1:** Wire the dungeon sounds:
  - **Mount and unmount:** `load('dungeon')`, then `loop('fire-loop')`. Unmount: `stopGroup('dungeon', 400)` and `stopGroup('combat')`.
  - **Footsteps:** `step` while the local player moves, at most every 320 ms.
  - **Room changes:**
    - `door` when a slide starts in `onRoomChange`.
    - First entry into a `treasure` room → `latch`.
    - First time the `secret` room becomes visible → `creak`.
    - First entry into the `ambrosius` room → `ambrosius`.
- [ ] **Step 2:** Run `npm run check -w www && npm run build -w www`. Expected: 0 errors.
- [ ] **Step 3: Real run** (memory `kilo-subagents`):
  - Serve `www/build` with a fake backend and `media/sfx` at `/cdn/sfx/`.
  - Open the boxes, arena and dungeon views in Playwright and confirm, from the network log, that only the view's groups are fetched.
  - Confirm no console errors, with the submodule present and with it absent.
  - Take screenshots of the reveal at 0.5 s and 1.6 s with a Common and a Legendary card: the frames must be identical at 0.5 s.
- [ ] **Step 4:** Commit: `feat(www): dungeon fire, footsteps and doors`.
