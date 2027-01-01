package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/skudra-go/ant"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	websession "github.com/yyewolf/rwbyadv3/web/session"
)

// TestHunts plans, edits and cancels a hunt over HTTP. It starts in a week, so
// the shared test database never has one running.
func TestHunts(t *testing.T) {
	p := newPanel(t)
	held := false
	for id, team := range map[string]string{"coco": "Team CFVY", "fox": "Team CFVY", "neon": "Team FNKI", "flynt": "Team FNKI"} {
		cards.Cards[id] = &cards.Card{ID: id, Name: id, Categories: []string{team}, Lootable: &held}
	}
	home, channel := p.adminID[:18], "123456789012345678"
	setting := models.DefaultGuildSetting(home)
	setting.NotificationChannelID = &channel
	if err := p.db.SaveGuildSetting(t.Context(), setting); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = p.db.Hunts.Where(ant.Eq(&models.Hunts.HomeGuildID, home)).Delete(ctx)
		_, _ = p.db.GuildSettings.Where(ant.Eq(&models.GuildSettings.GuildID, home)).Delete(ctx)
	})

	bearer := func(id string) string {
		sid, err := websession.CreateSession(t.Context(), p.db, id)
		if err != nil {
			t.Fatal(err)
		}
		return "Authorization: Bearer " + sid
	}
	admin := bearer(p.adminID)
	body := map[string]any{
		"name": "Winter hunt", "homeGuildId": home, "teams": []string{"Team CFVY", "Team FNKI"}, "goals": []int{5, 10},
		"startsAt": time.Now().Add(7 * 24 * time.Hour), "voteHours": 72, "huntHours": 168,
	}
	const path = "/apis/admin/hunts"
	if code := p.api.Post(path, body, bearer(p.player)).Code; code != http.StatusForbidden {
		t.Errorf("a player plans a hunt = %d, want 403", code)
	}
	if code := p.api.Get(path, bearer(p.player)).Code; code != http.StatusForbidden {
		t.Errorf("a player lists the hunts = %d, want 403", code)
	}
	if res := p.api.Post(path, body, admin); res.Code != http.StatusOK {
		t.Fatalf("plan = %d %s", res.Code, res.Body)
	}
	if code := p.api.Post(path, body, admin).Code; code != http.StatusBadRequest {
		t.Errorf("a second hunt = %d, want 400", code)
	}

	list := func() huntItem {
		t.Helper()
		var out struct{ Data huntsPage }
		res := p.api.Get(path, admin)
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil || len(out.Data.Hunts) == 0 {
			t.Fatalf("list = %v %s", err, res.Body)
		}
		if len(out.Data.Teams) != 2 || len(out.Data.Teams[0].Cards) != 2 {
			t.Errorf("held teams = %+v", out.Data.Teams)
		}
		return out.Data.Hunts[0]
	}
	h := list()
	if h.Name != "Winter hunt" || h.Status != "scheduled" || h.HuntEndsAt.Sub(h.StartsAt) != 240*time.Hour {
		t.Errorf("planned hunt = %+v", h)
	}
	if res := p.api.Post(path+"/"+h.ID+"/goals", map[string]any{"goals": []int{3, 6}}, admin); res.Code != http.StatusOK {
		t.Errorf("goals = %d %s", res.Code, res.Body)
	}
	if got := list().Goals; len(got) != 2 || got[0] != 3 {
		t.Errorf("goals = %v, want 3 and 6", got)
	}
	// No skip here: it would open the hunt in the shared database.
	if res := p.api.Post(path+"/"+h.ID+"/cancel", admin); res.Code != http.StatusOK {
		t.Errorf("cancel = %d %s", res.Code, res.Body)
	}
	if code := p.api.Post(path+"/"+h.ID+"/cancel", admin).Code; code != http.StatusBadRequest {
		t.Errorf("cancel twice = %d, want 400", code)
	}
}
