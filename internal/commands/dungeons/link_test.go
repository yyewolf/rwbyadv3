package dungeons

import (
	"testing"

	"uuid"
)

func TestDungeonURL(t *testing.T) {
	id := uuid.MustParse("5df5c6b5-e85c-4cfb-9ebb-52c889b13d63")
	cases := map[string]string{
		"https://rwby-preprod.yewolf.fr":  "https://rwby-preprod.yewolf.fr/dungeons/?dungeonId=5df5c6b5-e85c-4cfb-9ebb-52c889b13d63",
		"https://rwby-preprod.yewolf.fr/": "https://rwby-preprod.yewolf.fr/dungeons/?dungeonId=5df5c6b5-e85c-4cfb-9ebb-52c889b13d63",
	}
	for base, want := range cases {
		got, err := dungeonURL(base, id)
		if err != nil {
			t.Fatalf("dungeonURL(%q): %v", base, err)
		}
		if got != want {
			t.Errorf("dungeonURL(%q) = %q, want %q", base, got, want)
		}
	}
}
