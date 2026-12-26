package arenas

import (
	"errors"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/skudra-go/ant"
	"github.com/yyewolf/lootkit"
	"github.com/yyewolf/lootkit/lootkittest"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// playerWithoutCard makes a player with no selected card.
func playerWithoutCard(t *testing.T, d *testEnv) *models.Player {
	t.Helper()

	p := models.NewPlayer(snowflake.New(time.Now()).String(), "arenas-db-test")
	if err := d.DB.Players.Insert(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

// enterPlayers enters every player into the arena.
func enterPlayers(t *testing.T, db *models.DB, a *models.Arena, players ...*models.Player) {
	t.Helper()
	for _, p := range players {
		if _, err := Enter(t.Context(), db, a.ID, p.ID); err != nil {
			t.Fatal(err)
		}
	}
}

// TestEnterCreatesThenReuses: a player's first Enter creates one fight row,
// and a second Enter reuses it.
func TestEnterCreatesThenReuses(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	p := startPlayer(t, d, true)

	f1, err := Enter(ctx, d.DB, arena.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	f2, err := Enter(ctx, d.DB, arena.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if f1.ID != f2.ID {
		t.Fatalf("second Enter returned row %s, want the same %s", f2.ID, f1.ID)
	}

	rows, err := d.DB.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arena.ID), ant.Eq(&models.PveFights.PlayerID, p.ID)).
		All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("%d fight rows, want 1", len(rows))
	}
	row := rows[0]
	if row.Kind != models.PveKindArena || row.Status != models.PveActive {
		t.Fatalf("row = kind %q status %q, want arena/active", row.Kind, row.Status)
	}
	player, err := d.DB.Players.Where(ant.Eq(&models.Players.ID, p.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if player.SelectedCardID == nil || row.CardID != *player.SelectedCardID {
		t.Fatalf("row card %s, want the selected %v", row.CardID, player.SelectedCardID)
	}
	if len(row.Fighters.V) != 0 || row.Seed != 0 || len(row.Choices.V) != 0 {
		t.Fatalf("row = fighters %v seed %d choices %v, want empty engine state", row.Fighters, row.Seed, row.Choices)
	}
}

// TestEnterNoSelectedCard: a player without a selected card is refused.
func TestEnterNoSelectedCard(t *testing.T) {
	d := newTestEnv(t)

	arena := insertArena(t, d, time.Now().Add(Duration))
	p := playerWithoutCard(t, d)

	if _, err := Enter(t.Context(), d.DB, arena.ID, p.ID); !errors.Is(err, ErrNoSelectedCard) {
		t.Fatalf("error = %v, want ErrNoSelectedCard", err)
	}
}

// TestEnterOverArena: an arena past its deadline takes no more players.
func TestEnterOverArena(t *testing.T) {
	d := newTestEnv(t)

	arena := insertArena(t, d, time.Now().Add(-time.Minute))
	p := startPlayer(t, d, true)

	if _, err := Enter(t.Context(), d.DB, arena.ID, p.ID); !errors.Is(err, ErrArenaOver) {
		t.Fatalf("error = %v, want ErrArenaOver", err)
	}
}

// TestFlushAddsDamageAndGrowth: a flush adds each player's damage to the
// pool and grows it by PoolPerPlayer per new hitter.
func TestFlushAddsDamageAndGrowth(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	pa, pb := startPlayer(t, d, true), startPlayer(t, d, true)
	enterPlayers(t, d.DB, arena, pa, pb)

	res, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{pa.ID: 100, pb.ID: 50}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaActive {
		t.Fatalf("status = %q, want active", res.Status)
	}
	if res.DamageDealt != 150 || res.MaxHealth != 14000 {
		t.Fatalf("res = dealt %d max %d, want 150 / 14000", res.DamageDealt, res.MaxHealth)
	}
	if res.Shares != nil {
		t.Fatalf("shares = %+v, want none: the arena did not end", res.Shares)
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.DamageDealt != 150 || row.MaxHealth != 14000 {
		t.Fatalf("row = dealt %d max %d, want 150 / 14000", row.DamageDealt, row.MaxHealth)
	}

	fa, err := d.DB.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arena.ID), ant.Eq(&models.PveFights.PlayerID, pa.ID)).
		Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fa.BossDamage != 100 {
		t.Fatalf("player a BossDamage = %d, want 100", fa.BossDamage)
	}
}

// TestFlushWinsAndPays: the flush that empties the pool ends the arena,
// finishes its fights as wins and pays the loot once.
func TestFlushWinsAndPays(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	pa, pb := startPlayer(t, d, true), startPlayer(t, d, true)
	enterPlayers(t, d.DB, arena, pa, pb)
	liensA := liensOf(t, d, pa.ID)

	res, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{pa.ID: 8000, pb.ID: 1000}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaWon {
		t.Fatalf("status = %q, want won", res.Status)
	}
	if len(res.Shares) == 0 {
		t.Fatal("no shares in the result")
	}
	if top := res.Shares[0]; top.PlayerID != pa.ID || !top.Top {
		t.Fatalf("top share = %+v, want player a", top)
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != models.ArenaWon || row.DamageDealt != row.MaxHealth {
		t.Fatalf("row = %q dealt %d max %d, want won with an empty pool", row.Status, row.DamageDealt, row.MaxHealth)
	}

	rows, err := d.DB.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arena.ID)).
		All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range rows {
		if f.Status != models.PveFinished || f.Result == nil || *f.Result != models.PveResultWin {
			t.Fatalf("fight %s = %s/%v, want finished win", f.ID, f.Status, f.Result)
		}
	}

	if got := liensOf(t, d, pa.ID); got != liensA+res.Shares[0].Liens {
		t.Fatalf("player a liens = %d, want %d", got, liensA+res.Shares[0].Liens)
	}

	boxes, err := d.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, pa.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 || boxes[0].Type != models.LootBoxClassic {
		t.Fatalf("player a boxes = %+v, want one classic box", boxes)
	}
}

// TestFlushPaysLootOnce: a flush after the win changes nothing and pays
// nothing more.
func TestFlushPaysLootOnce(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	pa, pb := startPlayer(t, d, true), startPlayer(t, d, true)
	enterPlayers(t, d.DB, arena, pa, pb)

	if _, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{pa.ID: 8000, pb.ID: 1000}, 0); err != nil {
		t.Fatal(err)
	}
	liensA := liensOf(t, d, pa.ID)

	res, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{pa.ID: 500}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaWon {
		t.Fatalf("status = %q, want won", res.Status)
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.DamageDealt != row.MaxHealth {
		t.Fatalf("row = dealt %d max %d, want the pool left empty", row.DamageDealt, row.MaxHealth)
	}
	if got := liensOf(t, d, pa.ID); got != liensA {
		t.Fatalf("player a liens = %d, want %d: the win paid once", got, liensA)
	}

	boxes, err := d.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, pa.ID)).All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(boxes) != 1 {
		t.Fatalf("%d boxes, want 1: no second payout", len(boxes))
	}
}

// TestFlushAfterEndsAtDropped: damage that lands after EndsAt never reaches
// the pool.
func TestFlushAfterEndsAtDropped(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	pa := startPlayer(t, d, true)
	enterPlayers(t, d.DB, arena, pa)

	if _, err := d.DB.Arenas.
		Where(ant.Eq(&models.Arenas.ID, arena.ID)).
		Update(ctx, ant.Set(&models.Arenas.EndsAt, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}

	res, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{pa.ID: 500}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaActive {
		t.Fatalf("status = %q, want active: the deadline job has not run", res.Status)
	}

	row, err := d.DB.Arenas.Find(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.DamageDealt != 0 || row.MaxHealth != PoolBase {
		t.Fatalf("row = dealt %d max %d, want 0 / %d: the damage was dropped", row.DamageDealt, row.MaxHealth, PoolBase)
	}

	fa, err := d.DB.PveFights.
		Where(ant.Eq(&models.PveFights.ArenaID, &arena.ID), ant.Eq(&models.PveFights.PlayerID, pa.ID)).
		Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if fa.BossDamage != 0 {
		t.Fatalf("player a BossDamage = %d, want 0", fa.BossDamage)
	}
}

// TestActiveForGuildAndNext: ActiveForGuild returns the running arena only,
// and NextArenaAt is the cooldown after the last one.
func TestActiveForGuildAndNext(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	guild := snowflake.New(time.Now()).String()

	a, err := ActiveForGuild(ctx, d.DB, guild)
	if err != nil || a != nil {
		t.Fatalf("ActiveForGuild = %+v, %v, want nil, nil with no arena", a, err)
	}
	next, err := NextArenaAt(ctx, d.DB, guild)
	if err != nil || next != nil {
		t.Fatalf("NextArenaAt = %v, %v, want nil, nil with no guild setting", next, err)
	}

	active := &models.Arena{
		GuildID:   guild,
		BossType:  "beowolf",
		BossLevel: BossLevel,
		MaxHealth: MaxHealth(),
		Status:    models.ArenaActive,
		EndsAt:    time.Now().Add(Duration),
	}
	if err := d.DB.Arenas.Insert(ctx, active); err != nil {
		t.Fatal(err)
	}

	got, err := ActiveForGuild(ctx, d.DB, guild)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != active.ID {
		t.Fatalf("ActiveForGuild = %+v, want the active arena %s", got, active.ID)
	}

	lost := &models.Arena{
		GuildID:   guild,
		BossType:  "beowolf",
		BossLevel: BossLevel,
		MaxHealth: MaxHealth(),
		Status:    models.ArenaLost,
		EndsAt:    time.Now().Add(Duration),
	}
	if err := d.DB.Arenas.Insert(ctx, lost); err != nil {
		t.Fatal(err)
	}
	got, err = ActiveForGuild(ctx, d.DB, guild)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != active.ID {
		t.Fatalf("ActiveForGuild = %+v, want the active arena, not the lost one", got)
	}

	if _, err := d.DB.Arenas.
		Where(ant.Eq(&models.Arenas.ID, active.ID)).
		Update(ctx, ant.Set(&models.Arenas.EndsAt, time.Now().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	if a, err = ActiveForGuild(ctx, d.DB, guild); err != nil || a != nil {
		t.Fatalf("ActiveForGuild = %+v, %v, want nil once the deadline passed", a, err)
	}

	// NextArenaAt: the cooldown after the last arena.
	last := time.Now().Add(-time.Hour)
	setting := models.DefaultGuildSetting(guild)
	setting.LastArenaAt = &last
	if err := d.DB.SaveGuildSetting(ctx, setting); err != nil {
		t.Fatal(err)
	}
	next, err = NextArenaAt(ctx, d.DB, guild)
	if err != nil {
		t.Fatal(err)
	}
	if next == nil {
		t.Fatal("NextArenaAt = nil, want LastArenaAt + Cooldown")
	}
	if drift := next.Sub(last.Add(Cooldown)); drift > time.Millisecond || drift < -time.Millisecond {
		t.Fatalf("NextArenaAt = %v, want %v", *next, last.Add(Cooldown))
	}

	// Arenas off: no next arena.
	setting.ArenasEnabled = false
	if err := d.DB.SaveGuildSetting(ctx, setting); err != nil {
		t.Fatal(err)
	}
	if next, err = NextArenaAt(ctx, d.DB, guild); err != nil || next != nil {
		t.Fatalf("NextArenaAt = %v, %v, want nil while arenas are off", next, err)
	}
}

// TestFlushSkipsPlayersWithoutRow: damage from a player who never entered
// the arena reaches neither a row nor the pool.
func TestFlushSkipsPlayersWithoutRow(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	pa := startPlayer(t, d, true)
	enterPlayers(t, d.DB, arena, pa)

	res, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{pa.ID: 100, "nobody": 500}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.DamageDealt != 100 {
		t.Fatalf("dealt %d, want 100: a stranger's damage counted", res.DamageDealt)
	}
}

// TestFlushArenaDailyCap: a won arena pays a player less once arenas paid
// them a few times today, and nothing, not even the top box, at the cap.
func TestFlushArenaDailyCap(t *testing.T) {
	d := newTestEnv(t)
	ctx := t.Context()

	arena := insertArena(t, d, time.Now().Add(Duration))
	capped, half := startPlayer(t, d, true), startPlayer(t, d, true)
	enterPlayers(t, d.DB, arena, capped, half)
	for id, paid := range map[string]int{capped.ID: MaxRewardsPerDay, half.ID: 3} {
		if _, err := d.DB.PlayerLimits.Upsert(ctx,
			&models.PlayerLimit{PlayerID: id, DungeonsLeft: models.MaxDungeons, ArenasRewardedToday: paid},
			ant.OnConflict(&models.PlayerLimits.PlayerID),
		); err != nil {
			t.Fatal(err)
		}
	}
	liensCapped, liensHalf := liensOf(t, d, capped.ID), liensOf(t, d, half.ID)

	res, err := Flush(ctx, d.DB, lootkit.Locked(lootkittest.At(0.25, 0.5, 0.75)), arena.ID, map[string]int{capped.ID: 8000, half.ID: 6000}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaWon {
		t.Fatalf("status = %q, want won", res.Status)
	}
	shareOf := map[string]int64{}
	for _, s := range res.Shares {
		shareOf[s.PlayerID] = s.Liens
	}

	if got := liensOf(t, d, capped.ID); got != liensCapped {
		t.Errorf("capped player liens = %d, want %d: the cap pays nothing", got, liensCapped)
	}
	if n, err := d.DB.LootBoxes.Where(ant.Eq(&models.LootBoxes.PlayerID, capped.ID)).Count(ctx); err != nil || n != 0 {
		t.Errorf("capped top player boxes = %d (%v), want 0", n, err)
	}
	if got, want := liensOf(t, d, half.ID), liensHalf+shareOf[half.ID]*50/100; got != want {
		t.Errorf("player after 3 paid arenas: liens = %d, want %d (half the share)", got, want)
	}
	limits, err := d.DB.PlayerLimits.Where(ant.Eq(&models.PlayerLimits.PlayerID, half.ID)).Single(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if limits.ArenasRewardedToday != 4 {
		t.Errorf("arenas rewarded today = %d, want 4", limits.ArenasRewardedToday)
	}
}
