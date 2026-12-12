package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestFightPrintsEventsAndResult(t *testing.T) {
	var out bytes.Buffer
	code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "beta", "--seed", "1"}, &out)
	if code != 0 {
		t.Fatalf("fight exited %d, output:\n%s", code, out.String())
	}
	s := out.String()
	for _, want := range []string{"alpha", "beta", "action", "damage", "result:"} {
		if !strings.Contains(s, want) {
			t.Errorf("fight output missing %q, got:\n%s", want, s)
		}
	}
	if !strings.Contains(s, "wins") && !strings.Contains(s, "draw") {
		t.Errorf("result line names neither a winner nor a draw, got:\n%s", s)
	}
}

func TestBenchDeterministic(t *testing.T) {
	args := []string{"--cards", "testdata/cards", "bench", "alpha", "beta", "-n", "40"}
	var first, second bytes.Buffer
	if code := run(args, &first); code != 0 {
		t.Fatalf("first bench exited %d, output:\n%s", code, first.String())
	}
	if code := run(args, &second); code != 0 {
		t.Fatalf("second bench exited %d, output:\n%s", code, second.String())
	}
	if first.String() != second.String() {
		t.Errorf("two identical bench runs differ\nfirst:\n%s\nsecond:\n%s", first.String(), second.String())
	}
}

func TestCheckExitCode(t *testing.T) {
	if code := run([]string{"--cards", "testdata/broken", "check"}, io.Discard); code != 1 {
		t.Errorf("check with a broken card exited %d, want 1", code)
	}
	if code := run([]string{"--cards", "testdata/cards", "check"}, io.Discard); code != 0 {
		t.Errorf("check with valid cards exited %d, want 0", code)
	}
}

func TestUnknownCardErrors(t *testing.T) {
	if code := run([]string{"--cards", "testdata/cards", "fight", "alpha", "nope"}, io.Discard); code == 0 {
		t.Errorf("fight with an unknown card exited 0, want nonzero")
	}
	if code := run([]string{"--cards", "testdata/cards", "bench", "nope", "beta"}, io.Discard); code == 0 {
		t.Errorf("bench with an unknown card exited 0, want nonzero")
	}
}
