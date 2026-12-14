package cards

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the card rules: the stat formula, the skill and body
// classification, the validation limits and every card of the library as
// the game resolves it.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Card shape")
	b.Rule("attacks per card", AttacksPerCard)
	b.Rule("statuses", Statuses)
	b.Rule("card types", []CardType{CardTypeCharacter, CardTypeGrimm})
	b.Rule("a card needs a free attack (aura_cost 0, cooldown 0)", true)
	b.Rule("base health and aura must be > 0", true)

	b.Section("Stat formula: base 0, every stat at level × IV × rarity × buffs")
	zero := &Card{BaseStats: BaseStats{Speed: 7}}
	b.Linef("level iv rarity buffs -> health aura armor damage healing speed")
	for _, lvl := range []int64{1, 10, 25, 50, 100, 200} {
		for _, iv := range []float64{0, 50, 100} {
			for rarity := 0; rarity <= 5; rarity++ {
				for _, buffs := range []int{0, 3, 7} {
					s := ComputeStats(zero, lvl, iv, rarity, buffs)
					b.Linef("%d %g %d %d -> %d %d %d %d %d %d", lvl, iv, rarity, buffs,
						s.Health, s.Aura, s.Armor, s.Damage, s.Healing, s.Speed)
				}
			}
		}
	}
	base := &Card{BaseStats: BaseStats{Health: 100, Aura: 50, Armor: 10, Damage: 20, Healing: 15, Speed: 30}}
	s := ComputeStats(base, 1, 0, 0, 0)
	b.Linef("base stats are added as is: %+v", s)

	b.Section("Skill kinds from attack names")
	b.Rule("dash words", dashWords)
	b.Rule("ranged words", rangedWords)
	b.Rule("otherwise", SkillMelee)
	b.Rule("a declared kind wins when valid", []SkillKind{SkillMelee, SkillRanged, SkillDash})

	b.Section("Bodies")
	var over []string
	for id, body := range bodyOverrides {
		over = append(over, id+"="+body)
	}
	sort.Strings(over)
	b.Rule("character overrides", over)
	b.Rule("character heuristic", "2+ ranged attacks → ranged; armor ≥ 25 or health ≥ 175 → heavy; healing ≥ damage → caster; else light")
	for _, id := range []string{"nevermore", "teryx", "wyvern", "petra-geist", "nuckelavee", "queen-lancer", "regular-deathstalker", "cenitaur", "beowolf"} {
		b.Rule("grimm "+id, grimmBody(id))
	}

	b.Section("Library")
	cs, err := LoadCards("../../cards/yml")
	if err != nil {
		t.Fatalf("load cards: %v", err)
	}
	ids := make([]string, 0, len(cs))
	for id := range cs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	b.Rule("cards", len(ids))
	for _, id := range ids {
		writeCard(b, cs[id])
	}

	rulebook.Check(t, "rules", b)
}

func writeCard(b *rulebook.Book, c *Card) {
	parent := ""
	if c.Parent != nil {
		parent = " variant-of=" + c.Parent.ID
	}
	b.Linef("%s %q type=%s team=%s cats=%v body=%s%s", c.ID, c.Name, c.Type, c.Team, c.Categories, BodyOf(c), parent)
	b.Linef("  stats %+v", c.BaseStats)
	for _, a := range c.Attacks {
		b.Linef("  attack %s %q kind=%s power=%d speed=%d stun=%d heal=%d aura=-%d/+%d cd=%d script=%s effects=%s",
			a.ID, a.Name, AttackKind(&a), a.Power, a.Speed, a.Stun, a.Heal, a.AuraCost, a.AuraGain, a.Cooldown, a.Script, effects(a.Effects))
	}
	if sm := c.Semblance; sm != nil {
		b.Linef("  semblance %q aura=%d speed=%d power=%d heal=%d stun=%d effects=%s", sm.Name, sm.AuraCost, sm.Speed, sm.Power, sm.Heal, sm.Stun, effects(sm.Effects))
	}
	if len(c.State) > 0 {
		keys := make([]string, 0, len(c.State))
		for k := range c.State {
			keys = append(keys, fmt.Sprintf("%s=%v", k, c.State[k]))
		}
		sort.Strings(keys)
		b.Linef("  state %s", strings.Join(keys, " "))
	}
	if c.ScriptSource != "" {
		b.Linef("  script %s sha256=%x", c.Script, sha256.Sum256([]byte(c.ScriptSource)))
	}
}

func effects(es []Effect) string {
	parts := make([]string, len(es))
	for i, e := range es {
		parts[i] = fmt.Sprintf("%s:%s:%d/%dt", e.Status, e.Target, e.Strength, e.Turns)
		if e.Stat != "" {
			parts[i] += ":" + e.Stat
		}
	}
	return "[" + strings.Join(parts, " ") + "]"
}
