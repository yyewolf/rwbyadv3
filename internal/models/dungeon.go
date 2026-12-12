package models

import (
	"fmt"
	"math"
	"time"
)

type PlayerDungeonState struct {
	Max   int
	Left  int
	Reset time.Time
}

func (s *PlayerDungeonState) RenderUser() string {
	if s.Reset.Before(time.Now()) && s.Left == 0 {
		return "🕓 - `Dungeons` (soon)"
	}
	if s.Reset.Before(time.Now()) {
		return fmt.Sprintf("✅ - `Dungeons` (**%d/%d**)", s.Left, s.Max)
	}
	return fmt.Sprintf("🕓 - `Dungeons` (%s)", timeAgo(s.Reset))
}

// timeAgo formats t relative to now, e.g. "in 5 minutes" / "3 minutes ago".
func timeAgo(t time.Time) string {
	d := time.Until(t)
	prefix, suffix := "in ", ""
	if d < 0 {
		d, prefix, suffix = -d, "", " ago"
	}
	round := func(u time.Duration) int {
		return max(int(math.Round(float64(d)/float64(u))), 1)
	}
	unit := func(n int, singular string) string {
		if n == 1 {
			return fmt.Sprintf("%d %s", n, singular)
		}
		return fmt.Sprintf("%d %ss", n, singular)
	}
	if n := round(time.Second); n < 60 {
		return prefix + unit(n, "second") + suffix
	}
	if n := round(time.Minute); n < 60 {
		return prefix + unit(n, "minute") + suffix
	}
	if n := round(time.Hour); n < 24 {
		return prefix + unit(n, "hour") + suffix
	}
	if n := round(24 * time.Hour); n < 7 {
		return prefix + unit(n, "day") + suffix
	}
	return prefix + unit(round(7*24*time.Hour), "week") + suffix
}
