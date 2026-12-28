package cards

import "testing"

func TestAttackShape(t *testing.T) {
	for _, c := range []struct {
		a    Attack
		want SkillShape
	}{
		{Attack{Name: "Hammer Smash", Kind: SkillMelee, Power: 86}, ShapeHeavy},
		{Attack{Name: "Knife stab", Kind: SkillMelee, Power: 67, Cooldown: 3}, ShapeJab},
		{Attack{Name: "Scythe Sweep", Kind: SkillMelee, Power: 85}, ShapeSweep},
		{Attack{Name: "Hatred", Kind: SkillMelee, Power: 85, Cooldown: 3}, ShapeHeavy},
		{Attack{Name: "Parade", Kind: SkillMelee, Power: 59, Speed: 54}, ShapeJab},
		{Attack{Name: "Kick", Kind: SkillMelee, Power: 66, Stun: 62}, ShapeSweep},
		{Attack{Name: "Rend", Kind: SkillMelee, Power: 70}, ShapeSlash},
		{Attack{Name: "Take Cover", Kind: SkillMelee, Speed: 30}, ShapeSlash},
		{Attack{Name: "Thunder Bullets", Kind: SkillRanged, Power: 69}, ShapeSpread},
		{Attack{Name: "Sniper Shot", Kind: SkillRanged, Power: 95}, ShapePierce},
		{Attack{Name: "Nice Shot!", Kind: SkillRanged, Power: 74}, ShapeShot},
		{Attack{Name: "Petal Dash", Kind: SkillDash, Power: 45}, ""},
	} {
		if got := AttackShape(&c.a); got != c.want {
			t.Errorf("%s: %q, want %q", c.a.Name, got, c.want)
		}
	}
}
