package duel

import (
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
)

func TestClashWinnerTable(t *testing.T) {
	r := DefaultRules().Clash
	kinds := []string{"melee", "ranged", "dash", "none"}
	beats := map[[2]string]bool{{"dash", "ranged"}: true, {"ranged", "melee"}: true, {"melee", "dash"}: true}
	for _, a := range kinds {
		for _, b := range kinds {
			want := -1
			if beats[[2]string{a, b}] {
				want = 0
			} else if beats[[2]string{b, a}] {
				want = 1
			}
			if got := r.Winner(a, b); got != want {
				t.Errorf("Winner(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
	if r.BonusPct != 20 || !r.FirstStrike {
		t.Errorf("clash values = %d, %v", r.BonusPct, r.FirstStrike)
	}
	if got := strings.Join(r.Types(), ","); got != "dash,melee,ranged" {
		t.Errorf("Types = %s", got)
	}
}

func TestClashTypeDerivation(t *testing.T) {
	for _, c := range []struct {
		a    cards.Attack
		want string
	}{
		{cards.Attack{Power: 0, Name: "Take Cover"}, "none"},
		{cards.Attack{Power: 40, Name: "Sniper Shot"}, "ranged"},
		{cards.Attack{Power: 40, Name: "Petal Dash"}, "dash"},
		{cards.Attack{Power: 40, Name: "Scythe Sweep"}, "melee"},
		{cards.Attack{Power: 40, Name: "Sniper Shot", Clash: "melee"}, "melee"},
		{cards.Attack{Power: 0, Clash: "dash"}, "dash"},
	} {
		if got := ClashType(&c.a); got != c.want {
			t.Errorf("%+v -> %s, want %s", c.a, got, c.want)
		}
	}
}

func TestClashCustomType(t *testing.T) {
	r := DefaultRules().Clash
	beats := map[string][]string{"glyph": {"melee"}}
	for k, v := range r.Beats {
		beats[k] = v
	}
	r.Beats = beats
	if got := r.Winner("glyph", "melee"); got != 0 {
		t.Errorf("Winner(glyph, melee) = %d", got)
	}
	if got := r.Winner("melee", "glyph"); got != 1 {
		t.Errorf("Winner(melee, glyph) = %d", got)
	}
}

func TestCheckRejectsUnknownClash(t *testing.T) {
	mk := func(clash string) map[string]*cards.Card {
		c := dummyCard()
		c.ID = "clashy"
		c.Attacks[0].Clash = clash
		return map[string]*cards.Card{"clashy": c}
	}
	err := Check(mk("fire"), DefaultRules())
	if err == nil {
		t.Fatal("unknown clash accepted")
	}
	for _, s := range []string{"clashy", "dummy_smash", "fire"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q lacks %q", err, s)
		}
	}
	if err := Check(mk("none"), DefaultRules()); err != nil {
		t.Errorf("none rejected: %v", err)
	}
}
