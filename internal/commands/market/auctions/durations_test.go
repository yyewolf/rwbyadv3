package auctions

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
)

func auctionsIn(mode env.Mode) *Auctions {
	return &Auctions{deps: &deps.Deps{Config: &env.Config{Mode: mode}}}
}

func TestOneMinuteAuctionsStayOutOfProd(t *testing.T) {
	if auctionsIn(env.Prod).durationOffered(testDuration) {
		t.Error("prod offers the one-minute test auction")
	}
	if !auctionsIn(env.Preprod).durationOffered(testDuration) {
		t.Error("preprod lost the one-minute test auction")
	}
	for _, c := range auctionsIn(env.Prod).choices() {
		if c.Value == testDuration {
			t.Error("prod lists the one-minute test auction")
		}
	}
}

func TestDurations(t *testing.T) {
	if got := durationOf(testDuration); got != time.Minute {
		t.Errorf("test auction lasts %v", got)
	}
	if got := durationOf(24); got != 24*time.Hour {
		t.Errorf("a day lasts %v", got)
	}
	if auctionsIn(env.Prod).durationOffered(5) {
		t.Error("a forged duration is accepted")
	}
}
