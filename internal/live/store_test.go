package live

import "testing"

// TestDBStoreNoGuild: a dev browser without a guild and an Activity opened
// in a DM both mean "no arena", without touching the database (nil here).
func TestDBStoreNoGuild(t *testing.T) {
	store := NewDBStore(nil, nil, true, nil, nil)

	guild, err := store.GuildOf(t.Context(), "dev", "a")
	if err != nil || guild != "" {
		t.Fatalf("GuildOf(dev) = %q, %v; want \"\", nil", guild, err)
	}

	state, next, err := store.ActiveArena(t.Context(), "")
	if err != nil || state != nil || next != nil {
		t.Fatalf("ActiveArena(\"\") = %v, %v, %v; want nothing", state, next, err)
	}
}
