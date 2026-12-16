package auctions

import (
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/deps"
	"github.com/yyewolf/rwbyadv3/internal/env"
	"github.com/yyewolf/rwbyadv3/internal/values"
)

func auctionsIn(mode values.Mode) *Auctions {
	return &Auctions{deps: &deps.Deps{Config: &env.Config{Mode: mode}}}
}

func TestOneMinuteAuctionsStayOutOfProd(t *testing.T) {
	if auctionsIn(values.Prod).durationOffered(testDuration) {
		t.Error("prod offers the one-minute test auction")
	}
	if !auctionsIn(values.Preprod).durationOffered(testDuration) {
		t.Error("preprod lost the one-minute test auction")
	}
	for _, c := range auctionsIn(values.Prod).choices() {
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
	if auctionsIn(values.Prod).durationOffered(5) {
		t.Error("a forged duration is accepted")
	}
}
