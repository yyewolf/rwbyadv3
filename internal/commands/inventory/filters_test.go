package inventory

import (
	"testing"
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func intPtr(v int) *int { return &v }

// sameFilters compares two filter sets, pointer fields included.
func sameFilters(a, b *Filters) bool {
	switch {
	case a == nil && b == nil:
		return true
	case a == nil || b == nil:
		return false
	case a.Name != b.Name || a.Kind != b.Kind || a.Favorites != b.Favorites:
		return false
	case (a.Rarity == nil) != (b.Rarity == nil):
		return false
	case a.Rarity != nil && *a.Rarity != *b.Rarity:
		return false
	case (a.MinLevel == nil) != (b.MinLevel == nil):
		return false
	case a.MinLevel != nil && *a.MinLevel != *b.MinLevel:
		return false
	}

	return true
}

func TestFiltersEncodeDecode(t *testing.T) {
	tests := []struct {
		name  string
		token string
		want  *Filters
		ok    bool
	}{
		{
			name:  "none marker",
			token: "-",
			want:  nil,
			ok:    true,
		},
		{
			name:  "empty token",
			token: "",
			want:  nil,
			ok:    true,
		},
		{
			name:  "empty filters",
			token: (&Filters{}).Encode(),
			want:  nil,
			ok:    true,
		},
		{
			name:  "favorites only",
			token: (&Filters{Favorites: true}).Encode(),
			want:  &Filters{Favorites: true},
			ok:    true,
		},
		{
			name:  "rarity and level",
			token: (&Filters{Rarity: intPtr(2), MinLevel: intPtr(15)}).Encode(),
			want:  &Filters{Rarity: intPtr(2), MinLevel: intPtr(15)},
			ok:    true,
		},
		{
			name:  "name with spaces and slash",
			token: (&Filters{Name: "ruby rose/summer"}).Encode(),
			want:  &Filters{Name: "ruby rose/summer"},
			ok:    true,
		},
		{
			name:  "everything",
			token: (&Filters{Name: "Weiss", Rarity: intPtr(5), MinLevel: intPtr(0), Favorites: true}).Encode(),
			want:  &Filters{Name: "Weiss", Rarity: intPtr(5), MinLevel: intPtr(0), Favorites: true},
			ok:    true,
		},
		{
			name:  "unknown key",
			token: "x=1",
			ok:    false,
		},
		{
			name:  "garbage",
			token: "n=abc&r",
			ok:    false,
		},
		{
			name:  "bad rarity",
			token: "r=two",
			ok:    false,
		},
		{
			name:  "bad flag",
			token: "f=yes",
			ok:    false,
		},
		{
			name:  "store key alone is unknown",
			token: "kdeadbeef",
			ok:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DecodeFilters(tt.token, nil)

			if ok != tt.ok {
				t.Fatalf("DecodeFilters(%q) ok = %v, want %v", tt.token, ok, tt.ok)
			}
			if !sameFilters(got, tt.want) {
				t.Fatalf("DecodeFilters(%q) = %+v, want %+v", tt.token, got, tt.want)
			}
		})
	}
}

func TestFiltersEncodeDecodeRoundTrip(t *testing.T) {
	filters := &Filters{Name: "a/b c?d#e&f=g", Rarity: intPtr(3), MinLevel: intPtr(7), Favorites: true}

	token := filters.Encode()

	for _, forbidden := range []string{"/", " ", "?", "#"} {
		if containsRune(token, forbidden) {
			t.Fatalf("Encode() = %q, contains %q", token, forbidden)
		}
	}

	got, ok := DecodeFilters(token, nil)
	if !ok {
		t.Fatalf("DecodeFilters(%q) failed", token)
	}
	if !sameFilters(got, filters) {
		t.Fatalf("Encode/Decode roundtrip of %q gave %+v", token, got)
	}
}

func containsRune(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}

	return false
}

func TestFiltersStoreRoundTrip(t *testing.T) {
	store := NewFiltersStore(time.Minute)

	filters := &Filters{Name: "a very long name that would never fit a custom id", Rarity: intPtr(1)}

	key := store.Put(filters)
	if key == "" {
		t.Fatal("Put returned an empty key")
	}

	got := store.Get(key)
	if !sameFilters(got, filters) {
		t.Fatalf("Get(%q) = %+v, want %+v", key, got, filters)
	}
}

func TestFiltersStoreExpiry(t *testing.T) {
	store := NewFiltersStore(time.Millisecond)

	key := store.Put(&Filters{Name: "ruby"})

	time.Sleep(2 * time.Millisecond)

	if got := store.Get(key); got != nil {
		t.Fatalf("Get(%q) = %+v after expiry, want nil", key, got)
	}
}

func TestFiltersStoreNil(t *testing.T) {
	store := NewFiltersStore(time.Minute)

	if key := store.Put(nil); key != filterTokenNone {
		t.Fatalf("Put(nil) = %q, want %q", key, filterTokenNone)
	}
}

func TestFiltersMatch(t *testing.T) {
	ruby := &models.Card{
		ID:     uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Level:  10,
		Rarity: 2,
		Type:   &models.CardType{Name: "Ruby Rose"},
	}
	weiss := &models.Card{
		ID:     uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		Level:  3,
		Rarity: 4,
		Type:   &models.CardType{Name: "Weiss Schnee"},
	}

	favorites := map[uuid.UUID]bool{ruby.ID: true}

	tests := []struct {
		name    string
		card    *models.Card
		filters *Filters
		want    bool
	}{
		{name: "nil filters match", card: ruby, filters: nil, want: true},
		{name: "empty filters match", card: ruby, filters: &Filters{}, want: true},
		{name: "name hit", card: ruby, filters: &Filters{Name: "rose"}, want: true},
		{name: "name is case-insensitive", card: ruby, filters: &Filters{Name: "RUBY"}, want: true},
		{name: "name miss", card: ruby, filters: &Filters{Name: "weiss"}, want: false},
		{name: "rarity hit", card: ruby, filters: &Filters{Rarity: intPtr(2)}, want: true},
		{name: "rarity miss", card: ruby, filters: &Filters{Rarity: intPtr(4)}, want: false},
		{name: "level hit", card: ruby, filters: &Filters{MinLevel: intPtr(10)}, want: true},
		{name: "level miss", card: ruby, filters: &Filters{MinLevel: intPtr(11)}, want: false},
		{name: "favorited", card: ruby, filters: &Filters{Favorites: true}, want: true},
		{name: "not favorited", card: weiss, filters: &Filters{Favorites: true}, want: false},
		{
			name:    "combined hit",
			card:    ruby,
			filters: &Filters{Name: "ruby", Rarity: intPtr(2), MinLevel: intPtr(5), Favorites: true},
			want:    true,
		},
		{
			name:    "combined miss on level",
			card:    ruby,
			filters: &Filters{Name: "ruby", Rarity: intPtr(2), MinLevel: intPtr(50)},
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filters.Match(tt.card, favorites); got != tt.want {
				t.Fatalf("Match(%+v) = %v, want %v", tt.filters, got, tt.want)
			}
		})
	}
}

// TestFiltersMatchKind: the type filter picks only Grimm cards, or only
// cards that are not Grimm. A card the card library does not know counts as
// a character, as all cards were before Grimm.
func TestFiltersMatchKind(t *testing.T) {
	cards.Cards = map[string]*cards.Card{
		"ruby":    {ID: "ruby", Name: "Ruby Rose", Type: cards.CardTypeCharacter},
		"beowolf": {ID: "beowolf", Name: "Beowolf", Type: cards.CardTypeGrimm},
	}
	t.Cleanup(func() { cards.Cards = nil })

	ruby := &models.Card{ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), CardType: "ruby"}
	grimm := &models.Card{ID: uuid.MustParse("22222222-2222-2222-2222-222222222222"), CardType: "beowolf"}
	orphan := &models.Card{ID: uuid.MustParse("33333333-3333-3333-3333-333333333333"), CardType: "vanished"}

	tests := []struct {
		name string
		card *models.Card
		kind CardKind
		want bool
	}{
		{name: "grimm filter takes a grimm", card: grimm, kind: KindGrimm, want: true},
		{name: "grimm filter drops a character", card: ruby, kind: KindGrimm, want: false},
		{name: "character filter takes a character", card: ruby, kind: KindCharacters, want: true},
		{name: "character filter drops a grimm", card: grimm, kind: KindCharacters, want: false},
		{name: "unknown card counts as a character", card: orphan, kind: KindCharacters, want: true},
		{name: "unknown card is not a grimm", card: orphan, kind: KindGrimm, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filters := &Filters{Kind: tt.kind}
			if got := filters.Match(tt.card, nil); got != tt.want {
				t.Fatalf("Match(%s filter, %s) = %v, want %v", tt.kind, tt.card.CardType, got, tt.want)
			}
		})
	}
}

// TestFiltersKindEncodeDecode: the type filter rides in component custom ids
// like the other filters, and an unknown kind is refused.
func TestFiltersKindEncodeDecode(t *testing.T) {
	tests := []struct {
		name  string
		token string
		want  *Filters
		ok    bool
	}{
		{
			name:  "grimm kind",
			token: "t=grimm",
			want:  &Filters{Kind: KindGrimm},
			ok:    true,
		},
		{
			name:  "characters kind",
			token: "t=characters",
			want:  &Filters{Kind: KindCharacters},
			ok:    true,
		},
		{
			name:  "unknown kind",
			token: "t=dungeons",
			ok:    false,
		},
		{
			name:  "kind combined with name",
			token: (&Filters{Kind: KindGrimm, Name: "beo"}).Encode(),
			want:  &Filters{Kind: KindGrimm, Name: "beo"},
			ok:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DecodeFilters(tt.token, nil)

			if ok != tt.ok {
				t.Fatalf("DecodeFilters(%q) ok = %v, want %v", tt.token, ok, tt.ok)
			}
			if !sameFilters(got, tt.want) {
				t.Fatalf("DecodeFilters(%q) = %+v, want %+v", tt.token, got, tt.want)
			}
		})
	}
}

// TestKindFiltersNotEmpty: a kind filter alone must not count as empty, or
// it would be dropped instead of applied.
func TestKindFiltersNotEmpty(t *testing.T) {
	for _, kind := range []CardKind{KindGrimm, KindCharacters} {
		if f := (&Filters{Kind: kind}); f.Empty() {
			t.Errorf("a %s filter must not be empty", kind)
		}
	}
}
