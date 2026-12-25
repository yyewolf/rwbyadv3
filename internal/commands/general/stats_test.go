package general

import (
	"testing"
	"time"
)

func TestFormatUptime(t *testing.T) {
	cases := []struct {
		duration time.Duration
		want     string
	}{
		{30 * time.Minute, "30m"},
		{90 * time.Minute, "1h 30m"},
		{26 * time.Hour, "1d 2h 0m"},
		{90*time.Minute + 30*time.Second, "1h 30m"},
		{0, "0m"},
	}

	for _, tc := range cases {
		if got := formatUptime(tc.duration); got != tc.want {
			t.Errorf("formatUptime(%v) = %q, want %q", tc.duration, got, tc.want)
		}
	}
}

func TestRarityBreakdown(t *testing.T) {
	cases := []struct {
		name   string
		counts []rarityCount
		want   string
	}{
		{
			name:   "no cards",
			counts: nil,
			want:   "Common 0, Uncommon 0, Rare 0, Very rare 0, Legendary 0, Collector 0",
		},
		{
			name:   "counts land on their rarity",
			counts: []rarityCount{{Rarity: 2, Count: 12}, {Rarity: 0, Count: 3}, {Rarity: 5, Count: 1}},
			want:   "Common 3, Uncommon 0, Rare 12, Very rare 0, Legendary 0, Collector 1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rarityBreakdown(tc.counts); got != tc.want {
				t.Errorf("rarityBreakdown(%v) = %q, want %q", tc.counts, got, tc.want)
			}
		})
	}
}

func TestVersionLabel(t *testing.T) {
	cases := []struct {
		version string
		want    string
	}{
		{"", "dev"}, // local runs deploy nothing
		{"1.2.0", "1.2.0"},
		{"1.2.0-rc.3", "1.2.0-rc.3"},
	}

	for _, tc := range cases {
		if got := versionLabel(tc.version); got != tc.want {
			t.Errorf("versionLabel(%q) = %q, want %q", tc.version, got, tc.want)
		}
	}
}

func TestStartOfDay(t *testing.T) {
	now := time.Date(2026, 12, 13, 15, 42, 7, 0, time.UTC)

	start := startOfDay(now)

	if start.Year() != 2026 || start.Month() != time.December || start.Day() != 13 {
		t.Errorf("startOfDay kept the wrong date: %v", start)
	}
	if start.Hour() != 0 || start.Minute() != 0 || start.Second() != 0 || start.Nanosecond() != 0 {
		t.Errorf("startOfDay is not midnight: %v", start)
	}
	if !start.Before(now) {
		t.Errorf("startOfDay %v is not before %v", start, now)
	}
}
