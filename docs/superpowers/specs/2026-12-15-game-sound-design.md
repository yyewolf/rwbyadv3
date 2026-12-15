# Game sound

Status: design, brainstormed with the owner on 2026-12-15. Supersedes the synthesized
effects in `www/src/lib/duel/sound.ts`.

## Why

The design system (`design/`) works because it doesn't feel generated. Its colours and
art come from the game's own history, the owner chose the direction, and every screen
was checked by eye. The game's sound has none of that. The only sounds today are the
duel's Web Audio oscillators: clean sine and triangle beeps, a major arpeggio for
victory and a falling minor line for defeat, identical every time they play. That is
exactly the "AI-made" feel the owner wants gone.

Sound should do for the Activities what the design system did for the screens: make
opening packs, fighting in dungeons and arenas, and duelling feel like *handling
real things*, with one memorable musical moment that belongs to the game.

## Goals

- **A physical palette.** Almost every sound is a recording of real material: paper,
  card stock, leather, cloth, wood, metal, fire, recorded close and dry. Sounds are
  short, with a few longer ones (a dungeon fire loop, the pack jingle).
- **One signature tune.** The pack-opening jingle is the game's only melodic sound
  apart from victory (see Duel and arena below). Players should learn it and look
  forward to it, the way Ocarina of Time's chest jingle works.
- **Nothing gives away the result early.** A pack sounds and looks the same until its
  card is visible. Rarity may sound only after that.
- **Never the same sound twice in a row.** Every event has 3–5 rendered variants,
  plus a small random change in pitch and volume each time it plays.
- **The owner approves every sound by ear** on an audition page before it ships. The
  builder can't judge sound; the owner can.

## Non-goals

- **Trades get no sound for now.** The owner has no idea for them yet. The module
  should make them easy to add later.
- **No background music.**
- **No per-category volume sliders.** One mute toggle is enough for now.

## Anti-goals

These would count as failure even if everything technically works:

- **Synth-sounding effects:** oscillator beeps, "magic sweeps", stock MIDI timbres
  played straight. The owner rejected an interface pack and the plain win-jingle for
  exactly this.
- **Clichés:** the owner rejected a harp glissando as too cliché, and ringing metal
  "dings" were all dropped.
- **Any sound or animation that tells the rarity before the card is visible.**
- **Show audio:** no RWBY music or sound from the series (copyright).
- **Pack assets in a public repo** when their license forbids redistribution (see
  Licensing).

## Constraints

- **Where it runs:** the Activity runs inside Discord's iframe, on desktop and mobile
  webviews. Browsers allow sound only after a user gesture; the duel already handles
  this with `unlock()` on first pointer or key event.
- **Both repos are public:** `yyewolf/rwbyadv3` and the `cards` submodule
  (`yyewolf/rwbyadv3-data`). Card images are compiled into the binary from the
  submodule (`fs.go`, `//go:embed cards/img/*`) and served at `/cdn/cards/`.
- **Download size:** keep the whole sound set within about 4 MB, loaded per screen,
  so mobile users don't fetch dungeon sounds just to open a pack.

## Approaches considered

- **A. Pre-render every sound (chosen).** Offline scripts in the repo build each sound
  from the source packs: layering, the brass stack, detuning, room reverb, loudness
  matching, several variants each. The game only plays finished files, picking a
  variant at random with slight pitch and gain jitter.
  - *For:* every sound a player hears is one the owner approved on an audition page.
    The runtime code stays small, and rebuilding is one command.
  - *Against:* more files to download.
  - *Why chosen:* it keeps the owner as the ear for every sound, and it reuses the
    tools already proven during brainstorming.
- **B. Layer at runtime.** Ship raw source clips and mix recipes live in Web Audio.
  - *For:* endless variation and fewer files.
  - *Against:* nobody can audition what players actually hear, the client is more
    complex, and mobile loads more slowly.
  - *Why not chosen:* the first point alone, given the goal.
- **C. Keep synthesizing in code,** as the duel does today. Rejected: it's the sound
  being replaced.

## Design

### Sources

All sources were auditioned by the owner. Everything listed here was kept.

| Source | License | Used for |
|---|---|---|
| OGA `54-casino-sound-effects-cards-dice-chips` (Kenney) | CC0 | pack opening, card slaps and flips, chips |
| OGA `50-rpg-sound-effects` (Kenney) | CC0 | coins, leather, cloth, creaks, metal latch, doors, book |
| OGA `various-paper-sound-effects` | CC0 | paper rustle |
| OGA `footsteps-leather-cloth-armor` | CC0 / OGA-BY (dual) | footsteps, roll. Use under CC0 |
| OGA `fire-crackling` | CC0 | dungeon torch loop, Semblance layer |
| OGA `10-impactshield-blocks` | CC0 | blocks, hits |
| OGA `100-cc0-metal-and-wood-sfx` | CC0 | hits, Semblance metal layer |
| OGA `3-melee-sounds` | CC0 | hits |
| OGA `medieval-sound-effects-weapon-impacts` | CC0 | hits, weapon clashes |
| OGA `swishes-sound-pack` | CC0 | slashes, Semblance whoosh |
| OGA `51-ui-sound-effects-buttons-switches-and-clicks` | CC0 | interface clicks |
| OGA `win-jingle` | CC0 | the pack jingle (restacked, see below) |
| VSCO-2 CE (`github.com/sgossner/VSCO-2-CE`) | CC0 | real horn and cello for rarity accents; timpani if ever needed |
| **Monsters SFX Vol.1** by Riria / Ririsaurus | **use OK, commercial OK, credit optional, do not redistribute** | Grimm voices (growls and snarls only) |

OGA pages are `https://opengameart.org/content/<slug>`. The owner downloaded Monsters
SFX Vol.1 by hand; it was briefly at the repo root as `Monsters SFX Vol.1.rar`. Keep it out of both
public repos. An extracted copy is in the brainstorming scratchpad
(`monsters_dl/`), which a reboot clears.

The owner also rejected these: every chest, ding, metal-ping and book-page sound, the
dungeon ambience loops, the creature packs other than Monsters SFX Vol.1, stone
footsteps, crowd and applause, sword clashes, the Kenney *interface-sounds* pack, the
harp, and an original D-major motif.

Known gotcha: every VSCO-2 CE sample except the harp is named one octave **below** the
pitch it sounds. The brainstorming sampler corrects with `octave_fix=1`.

### Licensing and hosting

- **CC0 packs:** no obligations. A `CREDITS.md` next to the sound sources is
  courteous, not required.
- **Monsters SFX Vol.1:** we may ship sounds made from it inside the game. We may
  **not** put its files, or files rendered from it, anywhere the public can download
  them as a set: in particular not in either public repo.
- **Where the files live:** **open, the owner decides** between:
  1. a new **private** repo added as a submodule (same pattern as `cards`), embedded
     into the binary and served at `/cdn/sfx/`. CI needs a token to fetch it.
  2. **object storage** the server reads at startup, or proxies, at `/cdn/sfx/`.

  Rendered files from the CC0 sources could live in the public repo, but keeping
  every rendered sound in one place is simpler. *Builder's call, made here:* all
  rendered sounds go to the chosen private location. The CC0 sources and the render
  scripts stay in the public repo.

### Pipeline (offline)

- **Move the brainstorming scripts first.** As of 2026-12-15 they exist only in a
  session scratchpad, `/tmp/claude-1000/s/531578024154/scratchpad/tools/`, which a
  reboot clears. Move them into the repo before anything else. The chosen jingle is
  the `brass` entry of `STACKS` in `stacks.py`.
- **Location:** `tools/sfx/`, in Python 3 with numpy/scipy, plus ffmpeg. These are
  the brainstorming scripts (`sampler.py`, `compose.py`, `stacks.py`, `tiers.py`,
  `build_audition.py`), tidied up. *My call:* it's an offline dev tool, so Python is
  fine even though the repo is Go and TypeScript.
- **Command:** `task sfx` renders everything. `task sfx:audition` serves the
  audition page.
- **Manifest:** `tools/sfx/manifest` (YAML or JSON) declares every sound:
  - its id
  - its recipe: which source clips, with what layering, offsets, filters and room
  - how many variants
  - its loudness target
  - an `approved` flag set by the owner after listening

  Only approved sounds are written to the output.
- **One room:** every sound goes through the same short room reverb (about 1.1 s
  decay, low wet), so the set sounds like it happens in one place. The brass stack
  and the rarity accents use it already.
- **Loudness targets (my call; tune during audition):**
  - interface: −24 LUFS
  - combat one-shots: −20 LUFS
  - Grimm voices: −21 LUFS
  - the jingle: −17 LUFS
  - rarity accents: −19 LUFS
  - the fire loop: −32 LUFS
  - true peak: −1.5 dBTP for all

  Measure with `ffmpeg -af loudnorm` / `ebur128`, the same as during brainstorming.
- **Output:** MP3 at 44.1 kHz, which every Discord webview plays. One-shots are mono
  at 96 kbps, the jingle and loops stereo at 160 kbps. Names follow
  `<group>/<id>-<n>.mp3`.
- **The audition page** is generated from the same output and works as the one used
  in brainstorming: ★ / ✗ / ? marks and a "Copy for Claude" export. The owner's ★
  sets `approved`.

### Runtime module

`www/src/lib/sound/` replaces `duel/sound.ts`:

- **`unlock()` on the first gesture,** as today.
- **One global mute** in localStorage `rwby.sound.muted`. On first read, migrate the
  old `rwby.duel.muted`. The duel's existing mute button moves to a shared component,
  shown in every Activity view.
- **Sound groups** (`boxes`, `combat`, `dungeon`, `ui`) load on demand as each view
  mounts: fetch, then `decodeAudioData` into a cache.
- **`play(id, opts?)`:**
  - picks a variant without repeating the last one
  - applies ±3 % playback rate and ±1.5 dB gain jitter
  - routes through a master gain
- **Voice limits:** at most 4 voices of the same id at once, and at least 40 ms
  between starts of the same id, so a 60 fps combat stream can't machine-gun.
- **Stopping:** `stop(id, fadeMs)` for the jingle and loops. `loop(id)` for the fire.
- **Failure is silent:** a missing or undecodable file never breaks a screen.

### Pack opening (and the changes to the approved loot box flow)

The owner extended the "don't reveal" rule to the animation too, and dropped "Skip
animations". This changes parts of `2026-12-14-lootbox-redesign-design.md`.

**Single reveal** (`boxes/Reveal.svelte`):

- **Timing:**
  - Every pull uses the full timeline (card at 1.4 s, done at 2.0 s).
  - `revealLength()` and the `SHORT` timeline go away.
- **Colours:**
  - The flash and the rays use the **box** colour (`--tc`) until the card is
    visible.
  - The card's own frame and label keep the rarity colour (`--rc`).
- **Sound timeline:**
  - **0 s:** the real pack-open sound (`cards-pack-open`), then paper rustle under
    the shake.
  - **1.4 s, as the card lands:** a card slap (`card-place`), and the **jingle**
    starts.
    - The jingle is the OGA win-jingle restacked as **brass + strings + pizzicato +
      piano**: each part detuned ±6 cents and offset by about 10 ms like real
      players, low-passed at 7.5 kHz, in the shared room.
    - It's the same for every card.
    - This exact stack was the owner's pick (brainstorm candidate `brass`).
  - **On the jingle's final chord (about 1.4 s into it):** the **rarity accent**,
    since the card has been visible for a while by then.

    | Rarity | Accent |
    |---|---|
    | Common, Uncommon | none |
    | Rare | one real horn note |
    | Very Rare | horn dyad |
    | Legendary | horn triad + cello root |
    | Collector | horn triad + cello root + one bright extra |

    All accents use VSCO-2 CE samples in the jingle's key (its final chord is
    B♭ major).
  - **"Next box"** fades the jingle out over 150 ms.
- **Reduced motion:** `prefers-reduced-motion` is still honoured: no shake or flip.
  The sound timeline plays in full, since it's not motion. *My call; the owner was
  told.*

**Batch** (`boxes/Batch.svelte`):

- **Order:**
  - Cards flip in **draw order**, evenly spaced, with no pauses.
  - Once the last card has flipped, the grid **sorts** by rarity, as approved.
  - *My call:* flipping best-first, as today, tells the player the best pull from
    the first card.
  - `pauses()` and the early `best` check go away.
- **Sound:**
  - The pack-open sound once.
  - One jingle as the flips start.
  - A short card flick per flip, rate-limited, so a long batch riffles.
  - When the summary appears, the accent of the **best** card in the batch plays
    once.

**Removed:** the "Skip animations" toggle and its session flag (`Boxes.svelte`,
`Reveal.svelte`, `Batch.svelte`).

### Combat: dungeon and arena (shared)

Both modes share one engine and one event stream (`arena/net.ts` `Event.k` and
telegraphs), so they share one `combat` group.

| Event | Sound |
|---|---|
| `slash` | whoosh (swishes) |
| `hit` (landing on a Grimm) | weapon impact (medieval impacts / metal-and-wood / melee) layered with a clipped **Grimm growl fragment** |
| `hurt` (player hit) | blunt impact + leather thud |
| `roll` | cloth and leather swish + a scuff |
| `sem` (Semblance) | **physical:** heavy whoosh + metal ring + fire burst, layered (owner chose physical over musical) |
| `heal` | soft and physical: cloth + low warm fire swell. *My call*; to audition |
| `down` | heavy body drop (leather drop + low impact) |
| `boom` | heavy impact + fire burst |
| telegraph appears | **Grimm snarl:** a growl with a sharp attack, or the frothy growl. One per telegraph, when it first appears |
| Grimm dies | a growl pitched down that fades into a soft hiss, as it dissolves into black mist |
| boss enters | a long growl, pitched lower |
| `liens` pickup | coins (`handleCoins`) |
| `dust` pickup | chips clink (`chips-collide`): ceramic, not a ring |

- **Grimm voices** come only from Monsters SFX Vol.1 **growls** (`Monster_Growl*`,
  `Monster_LongGrowl*`, `Monster_FrothyGrowl`, `Leviathan_Growl*`). The owner chose
  growls and snarls. Grunts, roars, hisses (other than the death tail), groans,
  dinosaur and dragon sounds are out.
- **Variety:** a few growl files are reused at different pitches so Grimm types
  differ.

### Dungeon only

| Event | Sound |
|---|---|
| room ambience | a **torch fire loop** (fire-crackling), very low, crossfaded at the loop point |
| moving | armour footsteps (footsteps-leather-cloth-armor), rate-limited to the walk cycle |
| room change | door open (RPG doors) during the 0.25 s camera slide |
| `treasure` | metal latch + coins |
| `secret` | creak + stone-ish scrape from metal-and-wood |
| `clear` | metal latch, as the doors unlock |
| `boss` | see "boss enters" above |
| `ambrosius` | **left to the owner** during audition |

### Duel and arena

- **Duel:** the duel moves to the shared module.
  - `click` becomes a UI switch.
  - `reveal` becomes a card flip.
  - `hit` and `ko` take their combat equivalents.
  - `clash` becomes a metal-on-metal weapon impact.
  - `semblance` takes the physical Semblance.
- **Victory and defeat** (arena `EndMsg.won`, duel end):
  - *My call:* victory plays only the **final chord** of the brass stack. It's the
    one other musical moment, tied to the signature without replaying the pack
    jingle.
  - Defeat gets no music: a heavy drop and a low growl.
  - The owner should confirm both at audition.

## Left to the builder

- Exact clip choices, layering offsets and filter settings per sound. Every one goes
  through the audition page for the owner's ★.
- Manifest format and file layout inside `tools/sfx/`.
- Variant count per sound (3–5) and exact rate limits.
- Shared mute button component placement per view.
- Tests: the runtime module's variant picking and voice limiting are unit-testable.
  The rulebook goldens don't cover sound.

## Open for the owner

1. **Where rendered sounds live:** a private submodule or object storage (Licensing
   and hosting).
2. **Audition sign-off** on each group, especially the calls marked *my call* above:
   heal, victory and defeat, and the Ambrosius sound.
