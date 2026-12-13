package inventory

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/yyewolf/rwbyadv3/internal/models"
)

// filterTokenNone is the filter segment of a component custom id when no
// filter applies.
const filterTokenNone = "-"

// CardKind narrows a card listing to one card type.
type CardKind string

const (
	// KindCharacters shows the cards that are not Grimm, KindGrimm only
	// the Grimm ones.
	KindCharacters CardKind = "characters"
	KindGrimm      CardKind = "grimm"
)

// Filters narrows the cards an /inventory page shows. A nil *Filters means no
// filtering at all.
type Filters struct {
	Name      string   // substring of the card type name, case-insensitive
	Kind      CardKind // characters or grimm
	Rarity    *int
	MinLevel  *int
	Favorites bool
}

// Empty reports whether the filters select everything.
func (f *Filters) Empty() bool {
	return f == nil || (f.Name == "" && f.Kind == "" && f.Rarity == nil && f.MinLevel == nil && !f.Favorites)
}

// Match reports whether a card passes the filters. favorites is the player's
// set of favorited card ids.
func (f *Filters) Match(card *models.Card, favorites map[uuid.UUID]bool) bool {
	if f.Empty() {
		return true
	}

	if f.Favorites && !favorites[card.ID] {
		return false
	}

	if f.Rarity != nil && card.Rarity != *f.Rarity {
		return false
	}

	if f.MinLevel != nil && card.Level < int64(*f.MinLevel) {
		return false
	}

	switch f.Kind {
	case KindGrimm:
		if !card.IsGrimm() {
			return false
		}
	case KindCharacters:
		if card.IsGrimm() {
			return false
		}
	}

	if f.Name != "" {
		name := ""
		if card.Type != nil {
			name = card.Type.Name
		}
		if !strings.Contains(strings.ToLower(name), strings.ToLower(f.Name)) {
			return false
		}
	}

	return true
}

// Encode renders the filters as one compact component custom id segment.
// The card name is query-escaped, so the segment never contains a slash.
func (f *Filters) Encode() string {
	if f.Empty() {
		return filterTokenNone
	}

	var parts []string

	if f.Name != "" {
		parts = append(parts, "n="+url.QueryEscape(f.Name))
	}
	if f.Kind != "" {
		parts = append(parts, "t="+string(f.Kind))
	}
	if f.Rarity != nil {
		parts = append(parts, "r="+strconv.Itoa(*f.Rarity))
	}
	if f.MinLevel != nil {
		parts = append(parts, "l="+strconv.Itoa(*f.MinLevel))
	}
	if f.Favorites {
		parts = append(parts, "f=1")
	}

	return strings.Join(parts, "&")
}

// DecodeFilters parses a component custom id filter segment: what Encode
// wrote, the none marker, or a key handed out by the store. The last two
// yield no filters or the stored ones; unknown text yields ok=false.
func DecodeFilters(token string, store *FiltersStore) (*Filters, bool) {
	switch token {
	case "", filterTokenNone:
		return nil, true
	}

	if !strings.Contains(token, "=") {
		if store != nil {
			return store.Get(token), true
		}
		return nil, false
	}

	var filters Filters

	for _, part := range strings.Split(token, "&") {
		key, value, found := strings.Cut(part, "=")
		if !found {
			return nil, false
		}

		switch key {
		case "n":
			name, err := url.QueryUnescape(value)
			if err != nil {
				return nil, false
			}
			filters.Name = name
		case "t":
			switch CardKind(value) {
			case KindCharacters, KindGrimm:
				filters.Kind = CardKind(value)
			default:
				return nil, false
			}
		case "r":
			rarity, err := strconv.Atoi(value)
			if err != nil {
				return nil, false
			}
			filters.Rarity = &rarity
		case "l":
			level, err := strconv.Atoi(value)
			if err != nil {
				return nil, false
			}
			filters.MinLevel = &level
		case "f":
			if value != "1" {
				return nil, false
			}
			filters.Favorites = true
		default:
			return nil, false
		}
	}

	return &filters, true
}

// FiltersStore keeps the filter sets that are too long for a component
// custom id: a short key stands in for them. Entries expire; a hit extends
// them, so a player paging through keeps their filters.
type FiltersStore struct {
	mu  sync.Mutex
	ttl time.Duration

	entries map[string]filtersEntry
}

type filtersEntry struct {
	filters   *Filters
	expiresAt time.Time
}

// filtersStoreTTL is how long stored filters survive without being used.
const filtersStoreTTL = 15 * time.Minute

// NewFiltersStore returns a store whose entries live for ttl.
func NewFiltersStore(ttl time.Duration) *FiltersStore {
	return &FiltersStore{
		ttl:     ttl,
		entries: make(map[string]filtersEntry),
	}
}

// Put stores the filters and returns the short key that stands for them.
func (s *FiltersStore) Put(filters *Filters) string {
	if filters == nil {
		return filterTokenNone
	}

	key, err := newFiltersKey()
	if err != nil {
		// Randomness failing is unheard of; the filters are simply lost.
		return filterTokenNone
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.sweep(time.Now())
	s.entries[key] = filtersEntry{
		filters:   filters,
		expiresAt: time.Now().Add(s.ttl),
	}

	return key
}

// Get returns the filters stored under key, or nil when they are unknown or
// expired. A hit extends their life.
func (s *FiltersStore) Get(key string) *Filters {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[key]
	if !ok {
		return nil
	}

	now := time.Now()
	if now.After(entry.expiresAt) {
		delete(s.entries, key)
		return nil
	}

	entry.expiresAt = now.Add(s.ttl)
	s.entries[key] = entry

	return entry.filters
}

// sweep drops expired entries; the caller holds the lock.
func (s *FiltersStore) sweep(now time.Time) {
	for key, entry := range s.entries {
		if now.After(entry.expiresAt) {
			delete(s.entries, key)
		}
	}
}

// newFiltersKey hands out a short random key, distinct from anything Encode
// can write: encoded filters are key=value pairs, keys have no "=".
func newFiltersKey() (string, error) {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return "k" + hex.EncodeToString(raw[:]), nil
}
