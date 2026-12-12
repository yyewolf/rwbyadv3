package models

import (
	"github.com/skudra-go/ant/migrate"
	"github.com/skudra-go/ant/schema"
)

// MigrateConfig says where ant keeps the migrations: in dir/migrations, with
// the snapshot it diffs the models against. ant writes them and goose, at
// startup, applies them, so each file starts with goose's annotation.
func MigrateConfig(dir string) migrate.Config {
	return migrate.Config{
		Dir:         dir,
		VersionsDir: "migrations",
		Render: func(p *schema.Plan, d *schema.Dialect) (string, error) {
			script, err := schema.Script(d, p)
			if err != nil {
				return "", err
			}
			return "-- +goose Up\n" + script, nil
		},
		// goose and River keep their own tables.
		Ignore: []string{"goose_db_version", "river_*"},
	}
}
