# Changelog

The development record: every `feat` and `fix` between stable releases,
grouped by kind. The player-facing notes live at /changelog/ on the site
and in the Discord patch notes, built from the `player:` commit trailer
by tools/changelog.py.

## [2.9.0] - 2027-01-01
### Added

- **market:** Make the auction filters work
- **comeback:** Set the pace of the posts with an env var
### Changed

- Split the floor builder and fold repeated blocks
- Share the limits lock and drop dead code
### Fixed

- **cards:** Show the whole level on cards with EV

## [2.8.0] - 2027-01-01
### Added

- **admin:** Tell a player about a gift by dm
### Fixed

- **admin:** Color the checkboxes with the torch token

## [2.7.0] - 2027-01-01
### Added

- **votes:** Pay the vote reward when the vote arrives ([#217](https://github.com/yyewolf/rwbyadv3/pull/217))
- **hunts:** Community hunts that release held back teams
- **comeback:** Tell the servers that kept the bot that the game is back
- **hunts:** Tell fighters their box arrived
### Fixed

- **notifications:** Cancel dm jobs when the bot shares no guild with the player
- **config:** Accept announcement channels
- **boxes:** Show new cards in one row

## [2.6.0] - 2026-12-31
### Added

- **admin:** Replace /admin with an administration panel

## [2.5.1] - 2026-12-31
### Fixed

- **www:** Ship the og image the link embeds point at

## [2.5.0] - 2026-12-30
### Added

- **rewards:** /star pays a rare box, once per player and github account
- **duels:** Send each fighter their rewards on the end screen
- **design:** Clash type tokens and a shared card back
- **duel:** Play duels with a hand of cards
- **topgg:** Report the server count and commands to top.gg
### Fixed

- **duels:** Save a duel lost to missed turns

## [2.4.0] - 2026-12-30
### Added

- **live:** Smoother arena and dungeon fights, cleaner engine ([#199](https://github.com/yyewolf/rwbyadv3/pull/199))

## [2.3.0] - 2026-12-29
### Added

- **www:** Deal the homepage cards as a hand, shared CardFan
### Fixed

- **www:** Hold the homepage hand as tight as the welcome screen

## [2.2.0] - 2026-12-29
### Added

- **backpack:** Double card space and drop the box limit
### Fixed

- **legal:** Credit viz media as rwby owner

## [2.1.1] - 2026-12-29
### Fixed

- **report:** Keep the author out of public issues ([#190](https://github.com/yyewolf/rwbyadv3/pull/190))

## [2.1.0] - 2026-12-28
### Added

- **site:** Add the terms and privacy pages ([#187](https://github.com/yyewolf/rwbyadv3/pull/187))
- **cards:** Launch with 22 cards and hold the rest back

## [2.0.0] - 2026-12-28
### Added

- Added report command
- Add basic readme with some infos
- **db:** Switched from mongo to SQL
- **db:** Implement contextualized commands
- **commands:** Use contexts everywhere
- **dgo:** Switched from arikawa to disgo
- **sql:** Switched to sqlboiler
- Will now migrate automatically
- **commands:** /star
- **doc:** First step into the doc
- **commands:** Added context and /begin
- **web:** Added templating
- **jobs:** Added job handling
- **jobs:** Recurring jobs
- Open and inventory beginning
- Submodule
- Loot boxes and open
- Better card management
- **app:** Added easily usable command mentions
- Added loot boxes and cards
- Added footer and helpers
- Added profile
- Test github pages
- **docs:** Main branch published on /
- Discord web auth & cookies
- Nice tutorial for /begin
- **market:** Begin actual work on market
- Better auto gen
- More responsiveness
- Auctions
- Use temporal for long term jobs
- Small details, perfect :D
- Leveling up cards
- Move send dm to temporal
- Add level ups and some fixes
- Begin dungeon framework
- Add submodule
- **dungeon:** Added maze expansion
- **dungeons:** Updated ref
- Properly implement dungeons
- Properly end dungeons and send rewards
- Add confirmation handler and unify errors
- Add loot pkg
- Use loot tables for dungeons
- Add working dailies
- Finish market and enable caching in some places
- Rework usage of generics
- Models and first tests
- Migrate profile and add utils templates
- Migrated preprod commands
- Migrate lootboxes open
- Migrate dungeon enter
- Migrate semi passive xp gains
- Migrated inventory commands
- Migrate auction commands
- Migrate listings commands
- Migrated reward commands
- Migrated webn
- Migrate jobs
- Migrated github star
- Migrate latest piece
- Remove old models
- Update refs
- Loki and refactors
- **trade:** Add mvp
- **chart:** Add helm chart and migrations image
- Replace temporal and rabbitmq with river and an in-process event bus
- [**breaking**] Replace ent and atlas with ant and goose
- **models:** Add typed LoadPlayer with relation options
- **builder:** Add interaction middleware
- **cards:** Attacks, aura, semblance and script fields with deep variant merge
- **cards:** Compute stats when needed, including aura
- **duel:** Rules engine core
- **duel:** Status effects
- **duel:** Starlark card scripts
- **duel:** Smoke-test every card at startup
- **duelsim:** Balancing simulator
- **cards:** Sample scripted cards
- Add token foundation (canvas, rarity, grimm, teams, semantics)
- Vendor OFL fonts (Chakra Petch, Sora, JetBrains Mono)
- Add primitives (stone texture, focus rings, scrollbars, keyframes)
- Add motion tokens (durations and easings)
- Add rarity, lien and motion helpers with fallback clamping
- Add Button and RarityBadge components
- Add Panel and GameCard with rarity frames and holo
- Add StatBlock, ProgressBar, LienAmount HUD components
- Add toast store, Toaster and Modal
- Add Tabs, Input, Skeleton, TileGrid
- Scaffold docs site consuming design-core
- Forward onclick on Button
- Vendor jetbrains-mono latin-ext for lien glyph
- Tabs arrow-key navigation
- Portrait-first redesign, embed-bar panels and CardReveal
- Pointer-driven holo foil with 3D card tilt
- **www:** Load design system tokens and rarity helpers
- [**breaking**] **topgg:** Verify signed v1 webhooks, TOPGG_TOKEN becomes TOPGG_WEBHOOK_SECRET
- **duel:** Semblances resolve from YAML when no script defines them
- **models:** Add the player_card_favorites table
- **inventory:** Parse card references, with latest, in /info and /select
- **inventory:** Add /balance, /compare and /remove commands
- **inventory:** /favorite commands and /inventory filters
- Add character import script
- **cards:** Port v2 attacks and semblances
- **cards:** The full v2 roster, 184 cards with attacks, aura and semblances
- **player:** Grant gold stars on level-up and show them on /profile
- **settings:** Let players opt out of notification DMs
- **boxes:** Special and limited boxes are granted
- **duels:** Duels table and daily reward counter
- **duels:** Fight replay, state machine, timeouts and rewards
- **duels:** /duel command with buttons, embeds and engine wiring
- **player:** XPBoostUntil field and XPBoostActive check
- **xp:** XP boosts lift duel and message card XP rewards
- **shop:** /shop command to buy boosts, boxes, exchanges and slots
- **missions:** Expeditions table and a mission DM setting
- **missions:** /mission and /hunt commands with end jobs and rewards
- **missions:** XP boosts lift mission and hunt card XP
- **guild:** Guild settings, /config, /admin, /stats and /invite
- **design:** A11y follow-ups — modal focus trap, tabs panels, rest props
- **www:** Screenshot harness with API fixtures
- **www:** Landing on the design system
- **www:** Market on the design system
- **www:** Trade on the design system
- **cards:** Port v2 stat-changing semblances as YAML effects
- **grimm:** Port v2 Grimm as grimm cards, keep them out of normal boxes
- **missions:** V2 mission and hunt flavours
- **grimm:** Solo Grimm fights
- **grimm:** Grimm boxes, starter Grimm, hunts take Grimm
- **arenas:** Server arenas against a Grimm boss
- **activity:** Verify Discord proxy request signatures
- **cards:** Body, palette and attack kind heuristics for the arena
- **arenas:** Live fight simulation for the arena Activity
- **activity:** Token exchange, bearer sessions and activity config API
- **www:** Discord Activity shell with SDK login
- **arenas:** Websocket hub with practice rooms
- **www:** Arena client in the Activity; remove the prototype
- **app:** -modules flag; run the arena hub in the bot or alone
- **arenas:** Enter, load and flush arenas for the Activity
- **arenas:** Arena mode for the live fight
- **activities:** Discord activity instance client
- **cards:** Optional kind and look in card data, cardlook tool
- **arenas:** Join launches the Activity; remove the chat arena fight
- **arenas:** Arena rooms in the hub, persisted pool and loot
- **www:** Arena and practice in the Activity, end screen
- **dungeons:** Room templates
- **dungeons:** Floor generator
- **live:** Tile grid collision
- **dungeons:** Run rows and payout
- **live:** Dungeon runs with rooms, Grimm and traps
- **live:** Dungeon loot, special rooms and restore
- Dungeon practice in the Activity
- **dungeons:** Abandon idle runs, remove the old dungeon page
- **dungeons:** More rooms and first balance pass
- Dungeon runs launch the Activity
- **duel:** Clash types and matchup table
- **duel:** Clash resolution, on_clash hook and resource slot
- **duelsim:** Clash-aware policy and balance check
- **duelsim:** No-first-strike flag, mixed policy and clash follow-up data
- **duel:** Default clash to no first strike and a 10% bonus
- **duels:** 30 s turns, replay log and recap
- **duels:** Activity view and duel source
- **live:** Duel room over the activity socket
- **duels:** Join duel button replaces the move picker
- **www:** Duel activity screen
- **trades:** Offer model, migration and creation rules
- **trades:** Accept, decline, cancel and counter in one transaction
- **trades:** /trades launches the Activity; offer DMs open it
- **trades:** Activity trade API
- **www:** Trade screens in the Activity
- **trades:** Cap an offer at 25 cards per side
- **duels:** Accepting a challenge opens the Activity
- **rewards:** Duel and Grimm rewards fall off within the day
- **trades:** Show the sender's avatar on the offer DM
- **www:** Synthesized sound effects for the duel
- **www:** Duel victory takeover, sound toggle, phone gutters, copy without dots and dashes
- **cards:** Scarcity, release date and season kind
- **lootbox:** Weighted pick, fading newness, seasons, rarity floors
- **lootbox:** Three tiers, set boxes, migrate old box types
- **lootbox:** Transactional Open service behind /open
- **notifications:** Level-25 special box uses weighted pick
- **lootbox:** Box intent for Activity landing and announcements
- **web:** Boxes API with shelf, open and pull announcements
- **open:** /open launches the Activity
- **www:** Boxes Activity view with reveal and grid flip
- **models:** Player badges and veterans tables
- **badges:** Registry, awards and team collection badges
- **badges:** Award team badges when cards change hands
- **badges:** Profile field, /badges and admin grant
- **activity:** Show newly earned badges after opens and trades
- **veterans:** Welcome-back pack claimed at /begin
- **veterans:** Periodic claim and purge, badge backfill
- **veterans:** Import CLI
- **scripts:** Extract the veteran list from the v1 dump
- **activity:** Land launches by Discord activity instance
- **activity:** Game launches open the game they were pressed for
- **www:** Put the game screens on the design system
- **sfx:** Render pipeline, recipes for every group, audition page
- **cdn:** Serve the sound set at /cdn/sfx from media/
- **www:** Shared sound module with variants and voice limits
- **www:** The duel plays the recorded sound set
- **www:** Packs look and sound the same until the card shows
- **www:** Combat sound in the arena and the dungeon
- **www:** Dungeon fire, footsteps and doors
- **sfx:** Ship the approved sound set (all but heal, victory and defeat)
- **roleplay:** /rp and /roll
- **market:** Announce auctions in the server they started from
- **activity:** Settings API for players and server managers
- **activity:** Settings screen
- **www:** Tap the revealed card to return to the shelf instead of a Back button
- **activity:** Thumb-arc touch controls for dungeon and arena
- **activity:** Play without a mouse, smart dodge, tutorial
- **market:** One /market command, shared card lookup and pagination
- **shop:** Buy buttons on /shop view, one item table
- **profile:** Draw a profile banner, take a user, absorb /balance
- **dungeons:** /dungeons enter becomes /dungeons
- **dungeons:** Draw Ambrosius as the blue genie and sign his room as a pick-one shop
- **drops:** Capped, announced box drops with a server toggle
- **drops:** Chat messages drop loot boxes
- **activity:** A Home hub every screen goes back to
- **activity:** Collection, shop, dungeon runs and missions from Home
- **play:** /play opens the Activity on Home
- **profile:** Send the profile as a single picture
- **presence:** Keep the bot online with a fixed game status
- **upgrade:** EV on cards and the upgrade session model
- **upgrade:** Fights snapshot IV + EV
- **upgrade:** Fee and odds rules with rulebook
- **trades:** Ask whether a card is in an open trade
- **upgrade:** Upgrade sessions with auto-bank
- **upgrade:** /upgrade minigame and /info button
- **upgrade:** Show EV on the site, Activity and /compare
- **upgrade:** Decimal EV with shrinking random gains
- **www:** Show decimal EV
- **activity:** Upgrade API and launch; /upgrade opens the Activity
- **activity:** The Forge upgrade screen
- **activity:** Forge tutorial
- **monitoring:** Event, usage, stats tables with opening balances
- **ledger:** Balance writes that record events
- **ledger:** Record cards, boxes, market, trades, players, admin actions
- **monitor:** Command counts, active days, warn/error capture
- **monitor:** Nightly daily_stats, reconciliation, error log prune
- **monitor:** Nightly alt-farming pair score
- **web:** Admin monitoring API
- **www:** Admin monitoring shell, overview and economy
- **www:** Alt farming, players, activity, cards, market, health, events pages
- **activity:** Show IV on collection tiles
- **www:** Public stats page with the live pull wall
- **pulls:** In-process feed for the public stats page
- **boxes:** Publish opens to the public stats feed
- **stats:** SSE stream for the public stats feed
- **app:** Build, load and stop the public stats feed
- **stats:** Endless recent pulls, without the live label
- **money:** Unify lien displays, minify big amounts opt-in
- **dungeons:** Announce finished runs in the announcement channel
- **buffs:** Buff rules and apply
- **dust:** One dust crystal every ten levels
- **buffs:** /buff command and info button
- **buffs:** Activity buff endpoint and dust tokens
- **dungeons:** Rare dust mine room
- **dungeons:** Dust crystals pay out on a won run
- **forge:** Dust panel to buff cards
- **monitor:** Dust buffs and mines
- **dungeons:** Draw dust mines and crystals
- **forge:** A visible buff moment on the card
- **pve:** Start or resume a solo fight, drop the discord renderer
- **live:** Grimm fights in the duel room
- **activity:** Start a grimm fight from home
- **grimm:** /grimm fight and status launch the activity
- **activity:** Grimm fights from home and launches
- **activity:** The duel screen plays grimm fights
- **trades:** The inbox refreshes itself while it is on screen
- **trades:** A preview scene where an offer arrives mid session
- **trades:** A quiet nudge when a poll moves the inbox
- **sfx:** Background music candidates for the dungeon and arena
- **sfx:** Rock-leaning music candidates with real drums and electric guitar
- **sfx:** The rock candidates become songs
- **sfx:** The rock loops turn around, the guitar stops acting like a synth
- **sfx:** The guitar becomes a rig, not a bank of samples
- **sfx:** The rock candidates become real songs, and the horn leaves the band
- **sfx:** Publish the dungeon and arena music under runtime ids
- **www:** The dungeon and arena themes play as a quiet bed
- **cards:** Cards carry credits for authors and image authors
- **cards:** The lootable field opts cards out of the loot picks
- **info:** The card gets a drawn banner like the profile
- **bot:** Messages with buttons render as components v2 cards
- **www:** The guide moves onto the site as /docs
- **www:** Seo metadata and the card and rose brand mark
- **art:** One look for every card, drawn in its tier light
- **dungeons:** 34 more rooms, no repeats on a floor, faster ramp ([#129](https://github.com/yyewolf/rwbyadv3/pull/129))
- **dungeons:** Balance pass, longer fights and softer hits ([#127](https://github.com/yyewolf/rwbyadv3/pull/127))
- **dungeons:** Themed scenery, torches and props in place of plain pillars
- **art:** Write a 256px icon@2x thumbnail beside every icon
- **changelog:** Player patch notes from commit trailers ([#148](https://github.com/yyewolf/rwbyadv3/pull/148))
- **onboarding:** Welcome screen in the activity, one shared start, first steps on home ([#150](https://github.com/yyewolf/rwbyadv3/pull/150))
- **duels:** Every character has a dash, melee and ranged clash type
- **stats:** Show the running version
- **design:** Responsive top navigation and section bar
- **site:** Move stats, changelog and developer docs to a shared footer ([#176](https://github.com/yyewolf/rwbyadv3/pull/176))
- **info:** Card actions in an overflow menu on /info
- **dungeons:** Signature moves, new grimm, elites and attack shapes
- **dungeons:** Draw ten grimm after their card art
### Changed

- Smooth out auctions
- **web:** Migrate from templ/htmx to svelte and proper api
- **env:** Make env.Load pure and bootstrap slog in main
- **logging:** Replace global logrus with slog
- **commands:** Swap logrus entries for slog loggers
- **stars:** Pilot middleware + LoadPlayer command shape
- **web:** Replace echo with huma on net/http ServeMux
- Load players directly in topgg and message events
- [**breaking**] Convert all commands to middleware + struct builders
- [**breaking**] Replace interfaces.App with concrete deps.Deps
- Dissolve internal/utils
- **web:** Deduplicate market SSE preparation
- **models:** Drop card_stats, stats are computed from the card
- **models:** Drop the atlas baseline, no atlas-made database exists
- **models:** Name the max dungeon count once
- **inventory:** /balance reads gold stars directly
- **duel:** Shared greedy AI, exported fight helpers
- **arenas:** Keep the hub free of web packages
- Proxy check in internal/discordproxy; Discord client for the web module too
- **live:** Move the arena engine to internal/live
- **live:** Split the combat core out of the arena fight
- **settings:** Share the player and guild toggles
- **commands:** One ephemeral reply helper
- Every balance change goes through the ledger
- **dust:** Rename gold stars to dust crystals
- **duels:** View builders take fighters, not a duel row
- **profilecard:** The paint and faces move to a shared banner package
- **www:** The arena and the dungeon share the player's side of a fight
- **live:** One file per kind of room
- The market, missions, shop and dungeon rules leave the command and web layers
- Pass the fight engines and the arena refresher instead of globals
- **loottables:** Make the loot table library generic and standalone
- Drop the utils package
- Move the run mode into env and drop the values package
- Rename stats to dice and repo to bugtracker
- **web:** Fold the market api package into web/market
- **commands:** One package per menu area
- **market:** Take explicit dependencies instead of deps.Deps
- **deps:** Drops, veterans, missions, upgrade and dungeons declare their dependencies
- **duels:** Take explicit dependencies instead of deps.Deps
- **dungeons:** Sunset floor versions 1 and 2, every run builds today's floor
- **drops:** Roll chat drops from a lootkit table
- **daily:** Roll the daily reward from lootkit, drop pkg/loottables
- **levels:** Roll level up rewards from lootkit tables
- **missions:** Roll expedition rewards from lootkit tables
- **lootbox:** Pick cards from lootkit tables
- **dungeons:** Roll room loot from lootkit tables
- **dice:** Replace internal/dice with an injected lootkit source
- **rand:** Roll XP, Grimm levels, the Forge, /roll and mission flavor with lootkit
### Fixed

- Modified semver rules for bumping major
- Modified repository settings on branch protection
- Help component handling simplified
- **report:** Typo
- **ci:** Go generate
- **ci:** Generate templ only
- **ci:** Added submodules
- **rbmq:** Params
- **ci:** Submodules recursive
- **ci:** Relative site
- **ci:** Export var
- **ci:** To bash
- **ci:** Branches in for
- **ci:** Fetch all branches
- **ci:** Ignore error on missing docs
- **ci:** Deploy on dev
- **hotfix:** Cards
- **config:** Default is wrong
- **jobs:** Error on fail reschedule
- **jobs:** Rescheduling at correct place
- **context:** Use app
- Added link to documentation
- **ci:** Forgot to push font
- Task queue as a variable
- Add tailwind config
- Add all sources when building npm
- **market:** Fix job resiliency to crash
- Add checks and implement backpack properly
- **auction:** Auction end did not retrigger because of missing params
- Set dungeon reset to 24 hours in prod
- Dockerfile build dungeons
- Do not ask auth every single second
- Clear error message
- Some quickfixes
- Authstate.player_id should be optional
- **market:** Remove useless broadcast
- Escape database credentials and use constant format strings
- **commands:** Swap stars handler to slog to keep the build green
- **commands:** Derive help menus from registered commands
- Close the races and data bugs found in review
- **duel:** Double knockout draw and visible aura fallback
- **duel:** Require semblance function, allow while and recursion
- **duel:** Hooks see post-armor damage, single card prefix in Check errors
- Render GameCard icon paths as images
- Modal focus management
- Progressbar aria guards
- Input error association
- Generate component utilities for consumers via @source
- Legible labels for the near-black bloody rarity ramp
- Reserve glow for cards and hover, badges and idle panels go quiet
- **market:** Search the card type without a nested relation condition
- **cards:** Image lookup no longer loops forever, cards without images fail startup
- **app:** Never log Discord gateway payloads
- **daily:** Vote link defaults to the bot's top.gg page
- **dungeons:** Links open the game, and logging in leads back to it
- **inventory:** /remove only deletes a card that is still available
- **cards:** V2 stores damages and heal as percentages of the stat
- **duels:** Forget a cached fight when its turn fails to commit or the duel ends
- **www:** Landing polish and /invite route
- **www:** Compact one-line auction card header
- **www:** Equal-height listing cards
- **www:** Drop the stray hero badge on market home
- **www:** Denser trade card grid
- **www:** Footer links point at real targets
- **design:** GameCard keeps its size and one-line stats in narrow cells
- **duels:** Write duel rows explicitly instead of SaveChanges
- **market:** Send empty lists as [] so an empty market page renders
- **pve:** Add Grimm win Liens atomically
- **activity:** Refuse a public key of the wrong length
- **arenas:** Keep events raised by inputs between two steps
- **activity:** Let a local dev browser through without proxy headers
- **arenas:** A flush counts only damage of players in the arena
- **arenas:** An arena fight waits for the database to call the win
- **arenas:** Flush outside the room lock; no arena for a DM or plain dev browser
- **www:** Send Discord's root launch to the Activity page in the app too
- **www:** Break the launch redirect loop
- **discordproxy:** Let requests without proxy headers through
- **live:** Keep the arena boss hittable at an empty pool
- **live:** Leave the old room's enemies and shots behind
- Dungeon input deadlock and canvas size
- **dungeons:** Save the last tick, heartbeat live runs, announce abandons
- **dungeons:** Taken pickups leave the floor, dead Grimm stop attacking
- **duelsim:** First-strike flag, drop sample, correct balance note
- **live:** Duel room queries the source outside locks
- **duels:** Clear buttons on finished duel messages
- **duels:** Move names and clash bonus in state, mobile fit, lost-pick reset
- Keep disgo builder results in arena and grimm renders
- **live:** Duel room retries failed renders and catches up late joiners
- **live:** Only show active or finished duels by id; add engineSource DB test
- **duels:** Answer legacy move buttons; document empty components slice
- **duels:** Answer legacy buttons before refreshing the message
- **trades:** Lock both players in id order when creating an offer
- **trades:** Answer legacy trade buttons before the router drops them
- **trades:** Refresh a stale offer after a failed action, name the target, check Liens client-side
- **market:** Claim the card conditionally so a trade accept cannot race a listing, auction or mission
- **discord:** Route the confirmation and auction list buttons
- **discord:** Drop middle dots and em dashes from bot messages
- **www:** Align the duel recap cells and keep each clash relation whole
- **www:** Drop middle dots and em dashes from player-facing strings
- **www:** Align the trade action bar and error message with the panels
- **www:** One card per listing and auction, IVs rounded to one decimal
- **stats:** HasChance takes a percent, level-up drops now happen
- **web:** Pull announcements never ping
- **www:** Batch pauses before good pulls, names in the grid, summary after the flips
- **activity:** Center the boxes screens vertically
- **duels:** A turn timeout no longer resolves the turn twice
- **www:** Embed build files whose names start with an underscore
- **boxes:** Send an empty banner list as [] instead of null
- **activity:** A stale /open landing no longer hijacks a trade launch
- **market:** Show who is signed in, with sign in and sign out
- **activity:** Dungeon, duel and arena launches drop pending landings
- **www:** Sound limits count from start time; loops wait for a gesture and decoding
- **www:** The boxes view loads its shelf on mount again
- **www:** Give the batch sort an explicit flip duration (the default froze the page)
- **roleplay:** Guard cards without a definition
- **activity:** Give the announcement channel picker its own line
- **help:** Stop /help from caching an empty menu after a failed build
- **commands:** Make slash command registration resilient
- **daily:** Claim the vote before paying out; tidy /stats and /star
- **preprod:** Route /preprod backpacks to SetBackpack
- **help:** Route the select menu by creating its id with a slash
- **cdn:** Variant card images fall back to their base card's
- **upgrade:** No time-seeded fallback, sessions can never stay stuck open
- **upgrade:** Never charge more than the price the entry screen showed
- **docker:** Copy the presence binary into the final image
- **commands:** Keep the Activity entry point in the bulk command sync
- **activity:** Forge refusals name unavailable cards and the price change plainly
- **ledger:** Record new players' starting liens
- **monitor:** No writer recursion, keep usage on failed flush, wait for drains
- **monitor:** Leave-one-out sale price in alt score
- **web:** Admin API dust flows, auction sales, stable tests
- **www:** Stable chart colors per source, admin shell polish
- **www:** Distinct chart colors for every ledger source
- **www:** Parse computed color() values for chart alpha
- **www:** Admin pages follow URL changes, ref filter, dust axis
- Integrate admin monitoring with main's forge launch and EV hundredths
- **monitor:** Rollup excludes transfers, pins its day, tolerates missing keys
- **forge:** Simpler copy, no dashes
- **www:** Stats page reconnects, leads with recent pulls, animates live ones only
- **web:** Streams follow their client and register the stats route
- **market:** Write the event stream from its own handler
- **pulls:** Cap release messages, key side panel pulls, end streams without deadlines
- **pulls:** Round public pull times so the delay cannot be undone
- **forge:** Swing the hammer down onto the anvil, not up
- **forge:** Land the hammer head on the card, in front of it
- **forge:** Pin the card art to its window so tall art stays inside the frame
- **levelup:** Pay the every ten levels rewards at 10, 20, 30
- **dungeons:** Keep the dust mine at one floor in ten
- **forge:** Dust panel stats wrap between stats, price lives on the button
- **monitor:** Only runs that ended lost count their crystals as lost
- **buffs:** Show the dust balance on /buff, no promise once fully buffed
- **pve:** A user without a player gets the friendly refusal
- **live:** A failed grimm flee shows a plain line, not the raw error
- **pve:** Plain refusals when an arena fight blocks or no grimm exists
- **live:** Grimm reward notes reach the activity as plain text
- **activity:** An ended grimm fight drops its stale turn and clock
- **www:** Duel binds into state arrays, the dev server serves card art and sounds
- **sfx:** Plucked guitar instead of gated beeps
- **www:** Og image points at the card the landing page already serves
- **art:** Keep velvet's arm with a polygon instead of a box
- **cdn:** Let renewed card art reach clients that cached the old one
- **cards:** Version the icon urls in discord embeds too
- **web:** Expect the new hour-long cdn card cache in the routes test
- **dungeons:** Stop a crowd from trapping the player inside a corner wall
- **www:** Hero cards render the full art instead of the 128px icon
- **design:** Game cards offer the 2x thumbnail to hidpi screens
- **www:** The duel finale shows the full art
- **changelog:** Wrapped player notes keep their whole text
- **changelog:** Player notes start with a capital
- **app:** Lock the dice, keep early dms, survive a missing avatar, exit when the gateway fails
- **market:** Search card types through a nested relation again ([#161](https://github.com/yyewolf/rwbyadv3/pull/161))
- **duels:** Cap the loser card xp at its own win roll
- **models:** Flat 1.5x xp boost and a level 500 ceiling
- **chat:** Pay xp once a minute, 30 messages a day, never in dms
- **arenas:** Daily reward falloff per player
- **missions:** Count card level up to 100 in the liens bonus
- **duels:** No rewards for giving up early, nothing for the quitter
- **market:** Refuse bids on and purchases of your own sale
- **topgg:** Ignore a vote delivered again within 11 hours
- **design:** Let the nav playground demo links skip prerender
- **levels:** Roll box amounts from the level reached, as before
- **dungeons:** Give sabyr a muzzle, ears and fangs from the front
- **site:** Replace the expired support server invite
### Reverted

- **www:** Take back unfinished arena/dungeon edits pushed by mistake in 590d260

## [1.0.0] - 2024-04-27
### Added

- Template
- Added application base
- Added help command menu
- Added system menu & ping command
- Status is now related to environment
### Fixed

- Exec perms
- Test build workflow
- Settings
- Remove build workflow
- Mongo uri
- Auth source
- Mongo auth

[2.9.0]: https://github.com/yyewolf/rwbyadv3/compare/2.8.0...2.9.0
[2.8.0]: https://github.com/yyewolf/rwbyadv3/compare/2.7.0...2.8.0
[2.7.0]: https://github.com/yyewolf/rwbyadv3/compare/2.6.1...2.7.0
[2.6.0]: https://github.com/yyewolf/rwbyadv3/compare/2.5.1...2.6.0
[2.5.1]: https://github.com/yyewolf/rwbyadv3/compare/2.5.0...2.5.1
[2.5.0]: https://github.com/yyewolf/rwbyadv3/compare/2.4.0...2.5.0
[2.4.0]: https://github.com/yyewolf/rwbyadv3/compare/2.3.0...2.4.0
[2.3.0]: https://github.com/yyewolf/rwbyadv3/compare/2.2.0...2.3.0
[2.2.0]: https://github.com/yyewolf/rwbyadv3/compare/2.1.1...2.2.0
[2.1.1]: https://github.com/yyewolf/rwbyadv3/compare/2.1.0...2.1.1
[2.1.0]: https://github.com/yyewolf/rwbyadv3/compare/2.0.0...2.1.0
[2.0.0]: https://github.com/yyewolf/rwbyadv3/compare/1.0.0...2.0.0

