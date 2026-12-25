package general

import "testing"

// TestGuideURL: the Guide button needs an absolute address, so a bot that
// does not know its own base shows no button rather than a broken one.
func TestGuideURL(t *testing.T) {
	for _, tc := range []struct{ base, want string }{
		{"https://rwbyadventures.com", "https://rwbyadventures.com/docs/start/"},
		{"https://preprod.example/", "https://preprod.example/docs/start/"},
		{"", ""},
	} {
		if got := guideURL(tc.base); got != tc.want {
			t.Errorf("guideURL(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
}
