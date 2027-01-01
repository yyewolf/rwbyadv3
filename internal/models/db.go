package models

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
)

// DB is the database: one table per model.
type DB struct {
	ant.Context

	Players          ant.Table[Player]
	PlayerLimits     ant.Table[PlayerLimit]
	PlayerSettings   ant.Table[PlayerSetting]
	GuildSettings    ant.Table[GuildSetting]
	Cards            ant.Table[Card]
	CardTypes        ant.Table[CardType]
	CardFavorites    ant.Table[CardFavorite]
	Cookies          ant.Table[Cookie]
	AuthStates       ant.Table[AuthState]
	Dailies          ant.Table[Daily]
	Dungeons         ant.Table[Dungeon]
	Duels            ant.Table[Duel]
	GithubStars      ant.Table[GithubStar]
	Listings         ant.Table[Listing]
	LootBoxes        ant.Table[LootBox]
	Trades           ant.Table[Trade]
	ActivityLaunches ant.Table[ActivityLaunch]
	Auctions         ant.Table[Auction]
	AuctionBids      ant.Table[AuctionBid]
	Expeditions      ant.Table[Expedition]
	Arenas           ant.Table[Arena]
	PveFights        ant.Table[PveFight]
	PlayerBadges     ant.Table[PlayerBadge]
	Hunts            ant.Table[Hunt]
	HuntVotes        ant.Table[HuntVote]
	CardReleases     ant.Table[CardRelease]
	Veterans         ant.Table[Veteran]
	ComebackGuilds   ant.Table[ComebackGuild]

	Events      ant.Table[Event]
	UsageCounts ant.Table[UsageCount]
	PlayerDays  ant.Table[PlayerDay]
	ErrorLogs   ant.Table[ErrorLog]
	DailyStats  ant.Table[DailyStat]
	PairFlags   ant.Table[PairFlag]

	CardUpgradeSessions ant.Table[CardUpgradeSession]
}

// Probes name columns in queries: ant.Eq(&models.Players.ID, id).
var (
	Players          = ant.Fields[Player]()
	PlayerLimits     = ant.Fields[PlayerLimit]()
	PlayerSettings   = ant.Fields[PlayerSetting]()
	GuildSettings    = ant.Fields[GuildSetting]()
	Cards            = ant.Fields[Card]()
	CardTypes        = ant.Fields[CardType]()
	CardFavorites    = ant.Fields[CardFavorite]()
	Cookies          = ant.Fields[Cookie]()
	AuthStates       = ant.Fields[AuthState]()
	Dailies          = ant.Fields[Daily]()
	Dungeons         = ant.Fields[Dungeon]()
	Duels            = ant.Fields[Duel]()
	GithubStars      = ant.Fields[GithubStar]()
	Listings         = ant.Fields[Listing]()
	LootBoxes        = ant.Fields[LootBox]()
	Trades           = ant.Fields[Trade]()
	ActivityLaunches = ant.Fields[ActivityLaunch]()
	Auctions         = ant.Fields[Auction]()
	AuctionBids      = ant.Fields[AuctionBid]()
	Expeditions      = ant.Fields[Expedition]()
	Arenas           = ant.Fields[Arena]()
	PveFights        = ant.Fields[PveFight]()
	PlayerBadges     = ant.Fields[PlayerBadge]()
	Hunts            = ant.Fields[Hunt]()
	HuntVotes        = ant.Fields[HuntVote]()
	CardReleases     = ant.Fields[CardRelease]()
	Veterans         = ant.Fields[Veteran]()
	ComebackGuilds   = ant.Fields[ComebackGuild]()

	Events      = ant.Fields[Event]()
	UsageCounts = ant.Fields[UsageCount]()
	PlayerDays  = ant.Fields[PlayerDay]()
	ErrorLogs   = ant.Fields[ErrorLog]()
	DailyStats  = ant.Fields[DailyStat]()
	PairFlags   = ant.Fields[PairFlag]()

	CardUpgradeSessions = ant.Fields[CardUpgradeSession]()
)

// IsNotFound reports whether a query found no row.
func IsNotFound(err error) bool {
	return errors.Is(err, ant.ErrNotFound)
}

// Open maps the models onto a pgx pool, which the job queue shares.
func Open(pool *pgxpool.Pool, logger *slog.Logger) (*DB, error) {
	return ant.Wrap[DB](postgres.Dialect, stdlib.OpenDBFromPool(pool), ant.WithLogger(logger))
}

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies every pending migration. A Postgres advisory lock keeps
// two instances from migrating at once.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	return gooseUp(ctx, db)
}

func gooseUp(ctx context.Context, db *sql.DB) error {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrationsFS(), goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}

	_, err = provider.Up(ctx)

	return err
}

func migrationsFS() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err)
	}

	return sub
}
