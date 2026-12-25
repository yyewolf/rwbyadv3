package confirmation

import "testing"

func TestButtonIDLeadingSlash(t *testing.T) {
	tests := []struct {
		prefix     string
		i, correct int
		want       string
	}{
		{"auctions/add/abc/3600/confirmation", 1, 1, "/auctions/add/abc/3600/confirmation/ok"},
		{"auctions/add/abc/3600/confirmation", 2, 1, "/auctions/add/abc/3600/confirmation/not_ok/2"},
		{"remove-card/abc/confirmation", 0, 0, "/remove-card/abc/confirmation/ok"},
		{"/already/slashed", 3, 0, "/already/slashed/not_ok/3"},
	}
	for _, tt := range tests {
		if got := buttonID(tt.prefix, tt.i, tt.correct); got != tt.want {
			t.Errorf("buttonID(%q, %d, %d) = %q, want %q", tt.prefix, tt.i, tt.correct, got, tt.want)
		}
	}
}
