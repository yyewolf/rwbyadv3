package drops

import (
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/dice/dicetest"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

// TestRoll scripts the two rolls a chat message makes: the 1.5% drop
// chance, then the rare share among dropped boxes.
func TestRoll(t *testing.T) {
	for _, c := range []struct {
		drop, rare float64
		want       models.LootBoxType
		dropped    bool
	}{
		{0, 0.99, models.LootBoxRare, true},
		{0.0149, 0.95, models.LootBoxRare, true},
		{0.0149, 0.9499, models.LootBoxClassic, true},
		{0.0149, 0, models.LootBoxClassic, true},
		{0.0151, 0, "", false},
		{0.999, 0.99, "", false},
	} {
		got, ok := Roll(dicetest.At(c.drop, c.rare))
		if got != c.want || ok != c.dropped {
			t.Errorf("Roll(%v, %v) = %q, %v; want %q, %v", c.drop, c.rare, got, ok, c.want, c.dropped)
		}
	}
}

func TestChannelFor(t *testing.T) {
	set, empty := "2", ""
	for _, c := range []struct {
		configured *string
		want       string
	}{{nil, "1"}, {&empty, "1"}, {&set, "2"}} {
		got := channelFor(&models.GuildSetting{NotificationChannelID: c.configured}, "1")
		if got != c.want {
			t.Errorf("channelFor(%v) = %q, want %q", c.configured, got, c.want)
		}
	}
}

func TestAnnouncement(t *testing.T) {
	msg := Announcement("42", models.LootBoxRare, "/open")

	for _, part := range []string{"<@42>", "Rare box", "/open"} {
		if !strings.Contains(msg.Content, part) {
			t.Errorf("content %q lacks %q", msg.Content, part)
		}
	}
	m := msg.AllowedMentions
	if m == nil || len(m.Parse) != 0 || len(m.Users) != 0 || len(m.Roles) != 0 {
		t.Errorf("AllowedMentions = %+v, want none allowed", m)
	}
}
