// Command privacy answers a player's request for their data:
//
//	go run ./cmd/privacy export DISCORD_ID FILE
//	go run ./cmd/privacy erase DISCORD_ID
//	go run ./cmd/privacy erase -yes DISCORD_ID
//
// It connects with the bot's own database settings (MODE, DB_HOST, DB_PORT,
// DB_USER, DB_PASS, DB_DATABASE); in prod, through a kubectl port-forward.
//
// export writes a json copy to a new file only its owner can read. Read it
// before sending it, and send it in private.
//
// erase only says what it would delete, until it gets -yes. There is no way
// back but a backup.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/privacy"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	switch os.Args[1] {
	case "export":
		if len(os.Args) != 4 {
			usage()
		}
		export(os.Args[2], os.Args[3])
	case "erase":
		flags := flag.NewFlagSet("erase", flag.ExitOnError)
		yes := flags.Bool("yes", false, "really delete")
		_ = flags.Parse(os.Args[2:])
		if flags.NArg() != 1 {
			usage()
		}
		erase(flags.Arg(0), *yes)
	default:
		usage()
	}
}

func export(id, path string) {
	ctx := context.Background()
	pool := connect(ctx)
	defer pool.Close()

	data, err := privacy.Export(ctx, pool, id, time.Now())
	if err != nil {
		fail(err)
	}

	// A new file only: never write over another person's copy.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fail(err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		fail(err)
	}
	if err := f.Close(); err != nil {
		fail(err)
	}
	fmt.Println("wrote", path)
}

func erase(id string, yes bool) {
	ctx := context.Background()
	pool := connect(ctx)
	defer pool.Close()

	counts, err := privacy.Erase(ctx, pool, id, yes)
	if err != nil {
		fail(err)
	}
	if len(counts) == 0 {
		fmt.Println("nothing is stored about this id")
		return
	}
	for _, c := range counts {
		fmt.Printf("%6d %s\n", c.Rows, c.Table)
	}
	if yes {
		fmt.Println("deleted")
	} else {
		fmt.Println("dry run, nothing was deleted: run it again with erase -yes")
	}
}

func connect(ctx context.Context) *pgxpool.Pool {
	cfg, err := env.Load()
	if err != nil {
		fail(err)
	}
	pool, err := pgxpool.New(ctx, (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.Database.User, cfg.Database.Pass),
		Host:     cfg.Database.Host + ":" + cfg.Database.Port,
		Path:     "/" + cfg.Database.Database,
		RawQuery: "sslmode=disable",
	}).String())
	if err != nil {
		fail(err)
	}
	return pool
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: privacy export DISCORD_ID FILE | privacy erase [-yes] DISCORD_ID")
	os.Exit(2)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
