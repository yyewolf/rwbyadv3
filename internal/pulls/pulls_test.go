package pulls

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestUpdateJSONKeys pins the JSON contract the /stats page reads: exactly
// the allowed keys, no player id, no card id, and a null-free pulls list.
func TestUpdateJSONKeys(t *testing.T) {
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	upd := Update{
		Pulls: []Pull{{
			Key: "a41", CardType: "ruby", Name: "Ruby Rose", Rarity: 4,
			Grimm: false, IV: 92.31, At: at,
		}},
		Stats: Stats{
			Today: 1284, Week: 8120, ByRarity: [6]int{702, 340, 160, 71, 9, 2},
			BestToday:     &Pull{Key: "a12", CardType: "weiss", Name: "Weiss Schnee", Rarity: 3, IV: 99.1, At: at},
			LastCollector: nil,
		},
	}

	b, err := json.Marshal(upd)
	if err != nil {
		t.Fatal(err)
	}

	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sortedKeys(top), ","); got != "pulls,stats" {
		t.Fatalf("update keys %q, want pulls,stats", got)
	}

	var pulls []map[string]json.RawMessage
	if err := json.Unmarshal(top["pulls"], &pulls); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sortedKeys(pulls[0]), ","); got != "at,cardType,grimm,iv,key,name,rarity" {
		t.Fatalf("pull keys %q, want at,cardType,grimm,iv,key,name,rarity", got)
	}

	var stats map[string]json.RawMessage
	if err := json.Unmarshal(top["stats"], &stats); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sortedKeys(stats), ","); got != "bestToday,byRarity,lastCollector,today,week" {
		t.Fatalf("stats keys %q, want bestToday,byRarity,lastCollector,today,week", got)
	}

	// No player or card id goes out: the exact key sets above are that, and
	// the raw bytes must not carry any id-looking field either.
	for _, banned := range []string{"player", "cardID", "card_id", "id"} {
		if strings.Contains(string(b), `"id"`) || strings.Contains(string(b), banned) {
			t.Errorf("the update JSON carries %q: %s", banned, b)
		}
	}

	// The spec's example numbers round-trip.
	var back Update
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Pulls[0].Key != "a41" || back.Pulls[0].CardType != "ruby" || back.Pulls[0].IV != 92.31 {
		t.Errorf("pull round-trip = %+v", back.Pulls[0])
	}
	if back.Stats.ByRarity[4] != 9 || back.Stats.Week != 8120 {
		t.Errorf("stats round-trip = %+v", back.Stats)
	}
}

// TestEmptyPullsNotNull: an update with no pulls marshals pulls as [],
// never null: the page reads its length.
func TestEmptyPullsNotNull(t *testing.T) {
	b, err := json.Marshal(Update{Pulls: []Pull{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"pulls":[]`) {
		t.Fatalf("pulls = %s, want []", b)
	}
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
