package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCardlookRoundTrip(t *testing.T) {
	dir := t.TempDir()

	src := `# Ruby's file.
id: ruby
name: Ruby Rose
type: character
base_stats:
  health: 180
  aura: 80
attacks:
  - id: sweep
    name: Scythe Sweep
    power: 60
  - id: shot
    name: Sniper Shot
    power: 30
semblance:
  name: Petal Burst
`
	path := filepath.Join(dir, "ruby.yaml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// The dry run reports the file without changing it.
	changed, err := run(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != path {
		t.Fatalf("run() = %v, want [%s]", changed, path)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != src {
		t.Error("the dry run changed the file")
	}

	if _, err := run(dir, true); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)

	if !strings.Contains(s, "# Ruby's file.") {
		t.Error("the comment did not survive")
	}
	if !strings.Contains(s, "look:") {
		t.Error("look: was not added")
	}
	if !strings.Contains(s, "body: light") {
		t.Errorf("the guessed body is missing:\n%s", s)
	}
	if !strings.Contains(s, "palette:") {
		t.Error("the guessed palette is missing")
	}
	lookIdx := strings.Index(s, "look:")
	semblanceIdx := strings.Index(s, "semblance:")
	if lookIdx < 0 || semblanceIdx < 0 || lookIdx < semblanceIdx {
		t.Errorf("look: should come after semblance::\n%s", s)
	}
	if !strings.Contains(s, "name: Scythe Sweep\n    kind: melee") {
		t.Errorf("the sweep attack did not gain kind: melee after name:\n%s", s)
	}
	if !strings.Contains(s, "name: Sniper Shot\n    kind: ranged") {
		t.Errorf("the shot attack did not gain kind: ranged after name:\n%s", s)
	}

	// A second run changes nothing.
	changed, err = run(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 0 {
		t.Errorf("the second run reported %v", changed)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != s {
		t.Errorf("the second run changed the file:\n%s", after)
	}

	// And the dry run reports nothing left to do.
	changed, err = run(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 0 {
		t.Errorf("the dry run still reports %v", changed)
	}
}
