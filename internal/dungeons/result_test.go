package dungeons

import (
	"strings"
	"testing"
)

// TestResultLineDustWon: a won run's announcement names the Dust it paid.
func TestResultLineDustWon(t *testing.T) {
	reward := Reward{Liens: 801, Dust: 2, Won: true}
	msg := resultLine("Ruby", 5, "beat the boss", reward, 2)

	if !strings.Contains(msg, "2 ✨ Dust") {
		t.Errorf("won message %q lacks the Dust", msg)
	}
	if !strings.Contains(msg, "**Ruby** cleared 5 rooms and beat the boss: 801 Liens") {
		t.Errorf("won message %q lost its shape", msg)
	}
	if !strings.HasSuffix(msg, ".") {
		t.Errorf("won message %q does not end in a period", msg)
	}
}

// TestResultLineDustLost: a lost run's announcement mourns the crystal
// instead of paying it.
func TestResultLineDustLost(t *testing.T) {
	reward := Reward{Liens: 150}
	msg := resultLine("Ruby", 5, "was knocked out", reward, 2)

	if !strings.Contains(msg, "; the Dust crystal was lost.") {
		t.Errorf("lost message %q lacks the lost crystal", msg)
	}
	if strings.Contains(msg, "✨") {
		t.Errorf("lost message %q pays Dust anyway", msg)
	}
}

// TestResultLineNoCrystal: without a crystal the message never mentions
// Dust, won or lost.
func TestResultLineNoCrystal(t *testing.T) {
	msg := resultLine("Ruby", 5, "beat the boss", Reward{Liens: 801, Won: true}, 0)
	if strings.Contains(msg, "Dust") {
		t.Errorf("won message %q mentions Dust with none paid", msg)
	}

	msg = resultLine("Ruby", 5, "was knocked out", Reward{Liens: 150}, 0)
	if strings.Contains(msg, "Dust") {
		t.Errorf("lost message %q mentions Dust with none taken", msg)
	}
}
