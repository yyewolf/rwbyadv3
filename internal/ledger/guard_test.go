package ledger

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// directBalanceWrite matches a direct write to a player balance outside the
// ledger: an ant.Inc / ant.Dec / ant.Set on Liens, LiensInAuction or
// GoldStars, or an ant.F naming one in a whole-row save. Read conditions
// such as ant.Gte are allowed: they never change a balance.
var directBalanceWrite = regexp.MustCompile(`ant\.(Inc|Dec|Set|F)\(&models\.Players\.(Liens|LiensInAuction|GoldStars)\b`)

// TestNoDirectBalanceWrites fails when a non-test Go file outside
// internal/ledger and internal/models writes a player balance directly
// instead of going through the ledger, so no money path can silently bypass
// the record.
//
// The guard is a line-based tripwire: it only sees a call written on one
// line, so an ant.Inc split across lines would slip through it.
func TestNoDirectBalanceWrites(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate guard_test.go")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")

	var sites []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", ".claude":
				return filepath.SkipDir
			}
			if d.Name() == "ledger" || d.Name() == "models" {
				if parent := filepath.Base(filepath.Dir(path)); parent == "internal" {
					return filepath.SkipDir
				}
			}
			// A nested module or worktree carries its own go.mod or .git and
			// is not this module's code; leave it alone.
			if path != root {
				for _, marker := range []string{"go.mod", ".git"} {
					if _, statErr := os.Stat(filepath.Join(path, marker)); statErr == nil {
						return filepath.SkipDir
					}
				}
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}

		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(body), "\n") {
			if directBalanceWrite.MatchString(line) {
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					rel = path
				}
				sites = append(sites, rel+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(sites) > 0 {
		t.Fatalf("%d direct balance writes outside the ledger:\n%s",
			len(sites), strings.Join(sites, "\n"))
	}
}
