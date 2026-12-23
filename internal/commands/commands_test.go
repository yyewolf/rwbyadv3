package commands

import (
	"testing"

	"github.com/riverqueue/river"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

// TestCommandsAreValid builds the real command list, preprod commands
// included, and checks every command against Discord's limits. One invalid
// command makes Discord reject the whole bulk overwrite, so this runs in CI.
func TestCommandsAreValid(t *testing.T) {
	cmds := Commands(&deps.Deps{
		Config:  &env.Config{Mode: values.Preprod},
		Workers: river.NewWorkers(),
	}, Engines{})
	if len(cmds) == 0 {
		t.Fatal("no commands built")
	}
	if errs := Validate(cmds); len(errs) > 0 {
		for _, err := range errs {
			t.Error(err)
		}
	}
}
