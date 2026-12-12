// Command migrate writes database migrations from the models.
//
// Change a struct in internal/models, then, from the repository root, run
//
//	go run ./cmd/migrate diff <name>
//
// It compares the models with internal/models/migrations/schema.snapshot.json
// and writes the difference as a new SQL file next to it. Review the file: the
// bot applies it with goose when it starts. See help for the other commands,
// such as check, which fails if the models changed with no migration.
package main

import (
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func main() {
	migrate.Main[models.DB](postgres.Dialect, models.MigrateConfig("internal/models"))
}
