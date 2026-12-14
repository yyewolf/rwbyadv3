package lootbox

import "time"

// A season window is an inclusive month/day range that applies in any
// year. Windows may wrap the year end: xmas runs Dec 10 to Jan 6.
type season struct {
	start string // MM-DD, inclusive
	end   string // MM-DD, inclusive
}

var seasons = map[string]season{
	"summer":         {"07-01", "08-31"},
	"summer-v2":      {"07-01", "08-31"},
	"halloween":      {"10-15", "11-05"},
	"halloween-v2":   {"10-15", "11-05"},
	"xmas":           {"12-10", "01-06"},
	"cny":            {"01-20", "02-20"},
	"valentines-day": {"02-07", "02-21"},
	"easter":         {"03-25", "04-25"},
}

// InSeason reports whether a variant kind is inside its season at now.
// Kinds without a window (birthday, and anything not in the table) are
// never in season, so a new kind added to the yaml cannot leak into the
// general pool: it only drops from set boxes, card boxes and event
// grants.
func InSeason(kind string, now time.Time) bool {
	s, ok := seasons[kind]
	if !ok {
		return false
	}

	// Zero-padded month/day values compare like dates.
	md := now.Format("01-02")

	if s.start <= s.end {
		return s.start <= md && md <= s.end
	}
	// The window wraps the year end.
	return md >= s.start || md <= s.end
}
