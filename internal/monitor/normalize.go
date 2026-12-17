package monitor

import (
	"strings"
	"uuid"
)

// NormalizePath replaces the segments of a command path that name a thing —
// a UUID, a Discord snowflake, a long hex id — with ":id", so usage counts
// group every use of one command under its path instead of one row per id:
// "/trades/<uuid>/open" becomes "/trades/:id/open".
func NormalizePath(path string) string {
	segments := strings.Split(path, "/")
	for i, s := range segments {
		if isIDSegment(s) {
			segments[i] = ":id"
		}
	}
	return strings.Join(segments, "/")
}

// isIDSegment reports whether one path segment is an id: a UUID, an
// all-digit Discord snowflake of 15 digits or more, or a hex string of 16
// characters or more.
func isIDSegment(s string) bool {
	switch {
	case s == "":
		return false
	case isUUID(s):
		return true
	case len(s) >= 15 && isAll(s, '0', '9'):
		return true
	case len(s) >= 16 && isHex(s):
		return true
	}
	return false
}

// isUUID reports whether s parses as a UUID in any form Parse accepts,
// including the bare 32-hex-digit form.
func isUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

// isAll reports whether every rune of s is in [lo, hi].
func isAll(s string, lo, hi rune) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < lo || r > hi })
}

// isHex reports whether every rune of s is a hexadecimal digit, in either
// case.
func isHex(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F')
	})
}
