package monitor

import "testing"

// TestNormalizePath: segments that name a thing — a UUID, a Discord
// snowflake, a long hex id — become ":id", so all uses of one command count
// under its path instead of one row per id.
func TestNormalizePath(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain command", "/daily", "/daily"},
		{"two levels", "/shop/buy", "/shop/buy"},
		{"uuid", "/trades/f81d4fae-7dec-11d0-a765-00a0c91e6bf6/open", "/trades/:id/open"},
		{"snowflake", "/components/1783276000000000000", "/components/:id"},
		{"fourteen digits stay", "/components/12345678901234", "/components/12345678901234"},
		{"hex id", "/cards/f81d4fae7dec11d0", "/cards/:id"},
		{"short hex stays", "/cards/f81d4fae", "/cards/f81d4fae"},
		{"uppercase hex", "/cards/F81D4FAE7DEC11D0", "/cards/:id"},
		{"two ids", "/duels/1783276000000000000/round/f81d4fae-7dec-11d0-a765-00a0c91e6bf6", "/duels/:id/round/:id"},
		{"one segment stays", "duel_accept_1783276000000000000", "duel_accept_1783276000000000000"},
		{"empty", "", ""},
		{"root", "/", "/"},
	}

	for _, c := range cases {
		if got := NormalizePath(c.in); got != c.want {
			t.Errorf("%s: NormalizePath(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}
