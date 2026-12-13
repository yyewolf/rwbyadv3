package live

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/activities"
	"github.com/yyewolf/rwbyadv3/internal/arenas"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestDBStoreArena: the database-backed store resolves instances to their
// guild, and round-trips Enter, Flush and LoadArena against real arena
// rows.
func TestDBStoreArena(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := t.Context()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := models.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db, err := models.Open(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}

	loadCards(t)

	// A Discord API stand-in for the instance lookups; its users are
	// changed by the test as it goes.
	users := []string{"someone-else"}
	discord := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"instance_id": "i-real",
			"location":    map[string]any{"guild_id": "g-real", "channel_id": "c-real"},
			"users":       users,
		})
	}))
	defer discord.Close()

	store := NewDBStore(db, &activities.Client{BaseURL: discord.URL, AppID: "42", Token: "tok"}, true)

	// A dev instance resolves to its guild without asking Discord.
	guild := snowflake.New(time.Now()).String()
	got, err := store.GuildOf(ctx, "dev-"+guild, "player-1")
	if err != nil {
		t.Fatal(err)
	}
	if got != guild {
		t.Fatalf("dev instance resolved to guild %q, want %q", got, guild)
	}

	// A player who is not in a real instance is refused.
	if _, err := store.GuildOf(ctx, "i-real", "player-1"); !errors.Is(err, ErrForeignInstance) {
		t.Fatalf("error = %v, want ErrForeignInstance", err)
	}

	// A player with a selected card, like /begin then /select create.
	if _, err := db.Players.Upsert(ctx, models.NewPlayer("87", "arenastore"), ant.OnConflict(&models.Players.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CardTypes.Upsert(ctx, &models.CardType{ID: "ruby", Name: "Ruby Rose", SCategories: "team rwby;huntress"}, ant.OnConflict(&models.CardTypes.ID)); err != nil {
		t.Fatal(err)
	}
	card := &models.Card{
		PlayerID:        "87",
		CardType:        "ruby",
		Available:       true,
		Level:           10,
		IndividualValue: 50,
		Rarity:          2,
		Metadata:        models.CardMetadata{Location: "inventory"},
		OwnedAt:         time.Now(),
	}
	card.ExperiencePointsThreshold = card.GetNextLevelXP()
	if err := db.Cards.Insert(ctx, card); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdatePlayer(ctx, "87", ant.Set(&models.Players.SelectedCardID, &card.ID)); err != nil {
		t.Fatal(err)
	}

	// No arena runs yet, and no cooldown hint without a last one.
	state, next, err := store.ActiveArena(ctx, guild)
	if err != nil {
		t.Fatal(err)
	}
	if state != nil || next != nil {
		t.Fatalf("ActiveArena = %+v, %v, want nil, nil", state, next)
	}

	arena := &models.Arena{
		GuildID:   guild,
		BossType:  "beowolf",
		BossLevel: arenas.BossLevel,
		MaxHealth: arenas.PoolBase,
		Status:    models.ArenaActive,
		EndsAt:    time.Now().Add(arenas.Duration),
	}
	if err := db.Arenas.Insert(ctx, arena); err != nil {
		t.Fatal(err)
	}

	// Enter creates the player's fight row, once.
	if err := store.Enter(ctx, arena.ID, "87"); err != nil {
		t.Fatal(err)
	}

	state, _, err = store.ActiveArena(ctx, guild)
	if err != nil {
		t.Fatal(err)
	}
	if state == nil || state.ID != arena.ID || state.BossType != "beowolf" {
		t.Fatalf("ActiveArena = %+v, want the arena %s", state, arena.ID)
	}

	res, err := store.Flush(ctx, arena.ID, map[string]int{"87": 100}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaActive || res.DamageDealt != 100 {
		t.Fatalf("flush = %s dealt %d, want active/100", res.Status, res.DamageDealt)
	}

	state, err = store.LoadArena(ctx, arena.ID)
	if err != nil {
		t.Fatal(err)
	}
	if state.Damage["87"] != 100 {
		t.Fatalf("LoadArena damage = %v, want 100 for 87", state.Damage)
	}

	names, err := store.PlayerNames(ctx, []string{"87", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if names["87"] != "arenastore" || len(names) != 1 {
		t.Fatalf("names = %v, want only 87 → arenastore", names)
	}

	// The flush that empties the pool wins and pays the shares.
	res, err = store.Flush(ctx, arena.ID, map[string]int{"87": arenas.PoolBase}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != models.ArenaWon || len(res.Shares) == 0 {
		t.Fatalf("flush = %s with %d shares, want won with shares", res.Status, len(res.Shares))
	}

	// An ended arena takes no more entries.
	if err := store.Enter(ctx, arena.ID, "87"); !errors.Is(err, arenas.ErrArenaOver) {
		t.Fatalf("error = %v, want ErrArenaOver", err)
	}
}
