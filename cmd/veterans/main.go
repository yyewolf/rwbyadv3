// Command veterans imports the v1 veteran list into the veterans table:
//
//	go run ./cmd/veterans import CSV
//
// It connects with the bot's own database settings (MODE, DB_HOST, DB_PORT,
// DB_USER, DB_PASS, DB_DATABASE) — in prod, the kubectl port-forward of the
// migrated Postgres — and inserts every row of the CSV in one transaction,
// ON CONFLICT DO NOTHING: running it twice changes nothing and never resets
// a claim. It prints counts only — read, inserted, already present — never
// ids. It never migrates: it refuses to run when the veterans table is
// missing, so run the bot once before it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/veterans"
)

func main() {
	flag.Parse()
	if flag.NArg() != 2 || flag.Arg(0) != "import" {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/veterans import <csv>")
		os.Exit(2)
	}
	path := flag.Arg(1)

	cfg, err := env.Load()
	if err != nil {
		fail(err)
	}

	databaseURL := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.Database.User, cfg.Database.Pass),
		Host:     cfg.Database.Host + ":" + cfg.Database.Port,
		Path:     "/" + cfg.Database.Database,
		RawQuery: "sslmode=disable",
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, databaseURL.String())
	if err != nil {
		fail(fmt.Errorf("cannot open database pool: %w", err))
	}
	defer pool.Close()

	// The import never migrates — the bot owns the schema. Refuse a
	// database the veterans table is missing from instead of creating it
	// half-configured.
	var exists bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'veterans')`,
	).Scan(&exists); err != nil {
		fail(fmt.Errorf("cannot look up the veterans table: %w", err))
	}
	if !exists {
		fail(errors.New("the veterans table is missing: run the bot once so it migrates the database first"))
	}

	db, err := models.Open(pool, slog.Default())
	if err != nil {
		fail(fmt.Errorf("cannot map models: %w", err))
	}

	f, err := os.Open(path)
	if err != nil {
		fail(err)
	}
	defer f.Close()

	counts, err := veterans.Import(ctx, db, f)
	if err != nil {
		fail(err)
	}

	fmt.Printf("read %d, inserted %d, already present %d\n", counts.Read, counts.Inserted, counts.Present)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
