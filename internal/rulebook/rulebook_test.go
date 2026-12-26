package rulebook

import "testing"

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		v    any
		want string
	}{
		{0.1, "0.1"},
		{2.0, "2"},
		{map[string]int{"b": 2, "a": 1}, "{a=1 b=2}"},
		{"x", "x"},
		{[]int{1, 2}, "[1 2]"},
	} {
		if got := Format(c.v); got != c.want {
			t.Errorf("Format(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

func TestLines(t *testing.T) {
	b := New()
	b.Section("t")
	b.Lines("one\n  two\n")
	if got, want := b.String(), "## t\none\n  two\n"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestDiff(t *testing.T) {
	got := Diff("a\nb\nc\nd\n", "a\nb\nC\nd\n")
	want := "  b\n- c\n+ C\n  d"
	if got != want {
		t.Errorf("Diff:\n%s\nwant:\n%s", got, want)
	}
}
