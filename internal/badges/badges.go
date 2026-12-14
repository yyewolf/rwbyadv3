// Package badges keeps the game's badge registry and the records of who
// earned what. A badge is either granted (by an admin or the veteran
// import) or earned (awarded by the game when a condition is met, today
// the team-fan collections). The registry lives in code, pinned by the
// package's rulebook golden: ids are stable strings, never renamed or
// reused, and badges are permanent — losing a card never removes one.
package badges

// Kind says how a badge is obtained.
type Kind string

const (
	// KindGranted badges come from an admin or an import, not from play.
	KindGranted Kind = "granted"
	// KindEarned badges are awarded by the game when their condition is met.
	KindEarned Kind = "earned"
)

// Badge is one entry of the registry. Set is the card category a
// collection badge completes; empty on granted badges.
type Badge struct {
	ID          string
	Name        string
	Emoji       string
	Description string
	Kind        Kind
	Set         string
}

// registry lists every badge, in the order they are shown. The list
// matches v1/v2's team badges.
var registry = []Badge{
	{ID: "veteran", Name: "Veteran", Emoji: "🎖️", Description: "Played RWBY Adventures before v3.", Kind: KindGranted},
	{ID: "developer", Name: "Developer", Emoji: "🛠️", Description: "Builds RWBY Adventures.", Kind: KindGranted},
	{ID: "team-rwby", Name: "RWBY Fan", Emoji: "🌹", Description: "Has collected every member of Team RWBY.", Kind: KindEarned, Set: "Team RWBY"},
	{ID: "team-jnpr", Name: "JNPR Fan", Emoji: "🛡️", Description: "Has collected every member of Team JNPR.", Kind: KindEarned, Set: "Team JNPR"},
	{ID: "team-strq", Name: "STRQ Fan", Emoji: "🍂", Description: "Has collected every member of Team STRQ.", Kind: KindEarned, Set: "Team STRQ"},
	{ID: "team-cfvy", Name: "CFVY Fan", Emoji: "☕", Description: "Has collected every member of Team CFVY.", Kind: KindEarned, Set: "Team CFVY"},
	{ID: "team-fnki", Name: "FNKI Fan", Emoji: "🎧", Description: "Has collected every member of Team FNKI.", Kind: KindEarned, Set: "Team FNKI"},
	{ID: "team-ndgo", Name: "NDGO Fan", Emoji: "🌊", Description: "Has collected every member of Team NDGO.", Kind: KindEarned, Set: "Team NDGO"},
	{ID: "team-sssn", Name: "SSSN Fan", Emoji: "🐍", Description: "Has collected every member of Team SSSN.", Kind: KindEarned, Set: "Team SSSN"},
}

// All lists every badge in registry order.
func All() []Badge { return registry }

// Get resolves a badge id.
func Get(id string) (Badge, bool) {
	for _, badge := range registry {
		if badge.ID == id {
			return badge, true
		}
	}
	return Badge{}, false
}

// badgeForSet resolves the earned badge a card set completes.
func badgeForSet(set string) (Badge, bool) {
	for _, badge := range registry {
		if badge.Kind == KindEarned && badge.Set == set {
			return badge, true
		}
	}
	return Badge{}, false
}
