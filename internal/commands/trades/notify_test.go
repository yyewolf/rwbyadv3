package trades

import (
	"strings"
	"testing"
	"uuid"

	"github.com/disgoorg/disgo/discord"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func sampleTrade() *models.Trade {
	reason := "A card was listed on the market."
	return &models.Trade{
		ID:           uuid.New(),
		InitiatorID:  "1",
		ReceiverID:   "2",
		OfferCards:   []string{"a", "b"},
		ReceiveCards: []string{"c"},
		OfferLiens:   300,
		ReceiveLiens: 0,
		FailReason:   &reason,
	}
}

func embedText(m discord.MessageCreate) string {
	var b strings.Builder
	for _, e := range m.Embeds {
		b.WriteString(e.Title + "\n" + e.Description + "\n")
	}
	return b.String()
}

func TestOfferedMessage(t *testing.T) {
	tr := sampleTrade()
	msg, comps := offeredMessage(tr, "Ruby", "https://cdn.discordapp.com/avatars/1/a.png")

	text := embedText(msg)
	for _, want := range []string{"Ruby", "2 cards", "300 Liens", "1 card"} {
		if !strings.Contains(text, want) {
			t.Errorf("embed %q lacks %q", text, want)
		}
	}
	e := msg.Embeds[0]
	if e.Thumbnail == nil || e.Thumbnail.URL != "https://cdn.discordapp.com/avatars/1/a.png" {
		t.Errorf("thumbnail = %+v, want the sender's avatar", e.Thumbnail)
	}
	if e.Author == nil || e.Author.Name != "Ruby" || e.Author.IconURL != "https://cdn.discordapp.com/avatars/1/a.png" {
		t.Errorf("author = %+v, want the sender with their avatar", e.Author)
	}
	if noPic, _ := offeredMessage(tr, "Ruby", ""); noPic.Embeds[0].Thumbnail != nil {
		t.Error("an unknown avatar must leave the thumbnail out")
	}
	if len(comps) != 1 {
		t.Fatalf("components = %d, want 1 row", len(comps))
	}
	row, ok := comps[0].(discord.ActionRowComponent)
	if !ok || len(row.Components) != 1 {
		t.Fatalf("component = %#v, want a one-button row", comps[0])
	}
	btn, ok := row.Components[0].(discord.ButtonComponent)
	if !ok {
		t.Fatalf("row holds %T, want a button", row.Components[0])
	}
	if want := "/trades/" + tr.ID.String() + "/open"; btn.CustomID != want {
		t.Errorf("custom id = %q, want %q", btn.CustomID, want)
	}
	if btn.Label != "Open offer" {
		t.Errorf("label = %q", btn.Label)
	}
}

func TestClosedMessage(t *testing.T) {
	for _, tc := range []struct {
		status models.TradeStatus
		want   string
		reason bool
	}{
		{models.TradeAccepted, "accepted", false},
		{models.TradeDeclined, "declined", false},
		{models.TradeFailed, "listed on the market", true},
	} {
		tr := sampleTrade()
		tr.Status = tc.status
		msg, ok := closedMessage(tr)
		if !ok {
			t.Fatalf("%s: no message", tc.status)
		}
		text := embedText(msg)
		if !strings.Contains(text, tc.want) {
			t.Errorf("%s: embed %q lacks %q", tc.status, text, tc.want)
		}
		if !tc.reason && strings.Contains(text, "listed") {
			t.Errorf("%s: embed shows a reason: %q", tc.status, text)
		}
	}

	for _, s := range []models.TradeStatus{models.TradeCancelled, models.TradeExpired} {
		tr := sampleTrade()
		tr.Status = s
		if _, ok := closedMessage(tr); ok {
			t.Errorf("%s sends a DM", s)
		}
	}
}

func TestLegacyReply(t *testing.T) {
	for _, id := range []string{"accept_trade", "decline_trade"} {
		msg, ok := legacyReply(id)
		if !ok || !strings.Contains(msg, "/trades") {
			t.Errorf("%s: got %q, %v", id, msg, ok)
		}
	}
	for _, id := range []string{"", "/trades/x/open", "accept"} {
		if _, ok := legacyReply(id); ok {
			t.Errorf("%q should not be handled", id)
		}
	}
}
