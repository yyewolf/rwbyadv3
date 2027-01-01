package arenas

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/models"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// TestRulebook pins the server arenas: timing, spawning, the boss, the
// shared pool and how a won arena's loot is shared.
func TestRulebook(t *testing.T) {
	b := rulebook.New()

	b.Section("Arena")
	b.Rule("duration", Duration)
	b.Rule("cooldown between two arenas of a server", Cooldown)
	b.Rule("spawn chance per message (%)", SpawnChancePct)
	b.Rule("cooldown during a community hunt", HuntCooldown)
	b.Rule("spawn chance per message during a community hunt (%)", HuntSpawnChancePct)
	b.Rule("boss level", BossLevel)
	b.Rule("pool health at start", MaxHealth())
	b.Rule("pool growth per new damage dealer", PoolPerPlayer)
	b.Rule("smallest share that earns loot (%)", MinSharePct)
	b.Rule("share card XP multiplier (card.GetXPReward)", arenaCardXPMultiplier)
	b.Rule("won arenas a day that pay a player, on the duel falloff curve", MaxRewardsPerDay)

	b.Section("Spawning: enabled, last arena, roll -> spawns")
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		on   bool
		ago  time.Duration
		roll int
	}{{true, 0, 0}, {true, 0, 1}, {true, 0, 2}, {false, 0, 0}, {true, 4*time.Hour + 59*time.Minute, 0}, {true, 5 * time.Hour, 0}} {
		s := &models.GuildSetting{ArenasEnabled: c.on}
		if c.ago > 0 {
			last := now.Add(-c.ago)
			s.LastArenaAt = &last
		}
		b.Linef("%v %v %d -> %v", c.on, c.ago, c.roll, ShouldSpawn(s, now, c.roll, false))
	}

	b.Section("Shares of a 14000 pool: player damage -> liens (top)")
	fights := []*models.PveFight{
		{PlayerID: "a", BossDamage: 7000}, {PlayerID: "b", BossDamage: 3000}, {PlayerID: "b", BossDamage: 1000},
		{PlayerID: "c", BossDamage: 280}, {PlayerID: "d", BossDamage: 279}, {PlayerID: "e", BossDamage: 0}, {PlayerID: "", BossDamage: 500},
	}
	for _, s := range Shares(fights, 14000) {
		b.Linef("%s %d -> %d (%v)", s.PlayerID, s.Damage, s.Liens, s.Top)
	}

	b.Section("Bosses")
	cs, err := cards.LoadCards("../../cards/yml")
	if err != nil {
		t.Fatal(err)
	}
	previous := cards.Cards
	cards.Cards = cs
	defer func() { cards.Cards = previous }()
	var all, limited []string
	for id, def := range cs {
		if def.Type != cards.CardTypeGrimm {
			continue
		}
		all = append(all, id)
		for _, c := range def.Categories {
			if strings.EqualFold(c, "Limited") {
				limited = append(limited, id)
			}
		}
	}
	sort.Strings(all)
	sort.Strings(limited)
	b.Rule("candidates", all)
	b.Rule("limited, picked half the time", limited)
	seed(1)
	isLimited := map[string]bool{}
	for _, id := range limited {
		isLimited[id] = true
	}
	hits := 0
	const n = 10_000
	for range n {
		id, _ := pickBoss(seeded)
		if isLimited[id] {
			hits++
		}
	}
	b.Rule(fmt.Sprintf("limited bosses over %d seeded picks", n), fmt.Sprintf("%.1f%%", float64(hits)*100/n))

	rulebook.Check(t, "rules", b)
}
