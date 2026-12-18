package app

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/monitor"
)

// TestRollupJobArgsPinsDay: the periodic constructor resolves yesterday UTC
// when it runs, at enqueue time, so a retried rollup hours after midnight
// still rolls the day it was scheduled for.
func TestRollupJobArgsPinsDay(t *testing.T) {
	before := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	args, opts := rollupJobArgs()
	after := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)

	rollup, ok := args.(monitor.RollupArgs)
	if !ok {
		t.Fatalf("rollupJobArgs returned %T, want monitor.RollupArgs", args)
	}
	if rollup.Day != before && rollup.Day != after {
		t.Errorf("rollup day = %q, want yesterday UTC (%q or %q)", rollup.Day, before, after)
	}
	if _, err := time.Parse(time.DateOnly, rollup.Day); err != nil {
		t.Errorf("rollup day %q is not YYYY-MM-DD: %v", rollup.Day, err)
	}
	if opts != nil {
		t.Errorf("rollup insert opts = %v, want nil", opts)
	}
}
