package env

import "testing"

func TestIsAdmin(t *testing.T) {
	cases := []struct {
		name  string
		admin []string
		user  string
		want  bool
	}{
		{name: "empty config refuses everyone", admin: nil, user: "144472011924570113", want: false},
		{name: "listed id", admin: []string{"111", "222"}, user: "222", want: true},
		{name: "unlisted id", admin: []string{"111", "222"}, user: "333", want: false},
		{name: "spaces around ids are trimmed", admin: []string{" 111", "222 "}, user: "111", want: true},
		{name: "empty entries never match", admin: []string{"", "  "}, user: "", want: false},
		{name: "prefix of an id does not match", admin: []string{"111222"}, user: "111", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg Config
			cfg.AdminIDs = tc.admin

			if got := cfg.IsAdmin(tc.user); got != tc.want {
				t.Errorf("IsAdmin(%q) with ADMIN_IDS=%q = %v, want %v", tc.user, tc.admin, got, tc.want)
			}
		})
	}
}

func TestAdminIDsParseFromEnvironment(t *testing.T) {
	t.Setenv("MODE", "dev")
	t.Setenv("ADMIN_IDS", " 111,222 , 333")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	for _, id := range []string{"111", "222", "333"} {
		if !cfg.IsAdmin(id) {
			t.Errorf("IsAdmin(%q) = false, want true (ADMIN_IDS=%q)", id, " 111,222 , 333")
		}
	}
	if cfg.IsAdmin("444") {
		t.Error("IsAdmin(\"444\") = true, want false")
	}
}
