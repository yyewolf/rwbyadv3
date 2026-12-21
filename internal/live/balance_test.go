package live

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/dungeons"
	"github.com/yyewolf/rwbyadv3/internal/rulebook"
)

// pilot is a simulated dungeon player: how fast it presses skills, how fast
// it reacts to a telegraph and how often it bothers to. An idle pilot never
// sends an input.
type pilot struct {
	name  string
	idle  bool
	press float64 // seconds between two skill presses, hands are not a tick
	react float64 // seconds a telegraph is up before the pilot answers it
	dodge float64 // chance it answers a given telegraph at all
}

var (
	pilotIdle    = pilot{name: "idle", idle: true}
	pilotBrawler = pilot{name: "brawler", press: 0.5}
	pilotCasual  = pilot{name: "casual", press: 0.5, react: 0.35, dodge: 0.5}
	pilotSkilled = pilot{name: "skilled", press: 0.35, react: 0.25, dodge: 0.9}
)

// pilotBrain plays one run: it walks around walls and pits to the nearest
// Grimm, swings whatever is off cooldown and steps out of the telegraphs it
// notices.
type pilotBrain struct {
	pilot
	rng   *rand.Rand
	wait  float64      // until the next skill press
	noted map[int]bool // telegraph id → whether the pilot will dodge it
}

// pathStep is the direction from a to b around the tiles a walker cannot
// cross: a breadth first search over the grid, aiming at the next tile.
func pathStep(g *Grid, a, b vec) vec {
	sx, sy := g.TileAt(b)
	tx, ty := g.TileAt(a)
	if sx == tx && sy == ty {
		return b.sub(a).norm()
	}
	seen := map[[2]int]bool{{sx, sy}: true}
	queue := [][2]int{{sx, sy}}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, d := range [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			n := [2]int{c[0] + d[0], c[1] + d[1]}
			if n == [2]int{tx, ty} {
				next := vec{(float64(c[0]) + 0.5) * TileSize, (float64(c[1]) + 0.5) * TileSize}
				return next.sub(a).norm()
			}
			if seen[n] || g.solid(g.At(n[0], n[1]), false) {
				continue
			}
			seen[n] = true
			queue = append(queue, n)
		}
	}
	return b.sub(a).norm()
}

// clearShot reports whether nothing solid to a shot stands between a and b.
func clearShot(g *Grid, a, b vec) bool {
	d := b.sub(a)
	n := int(d.len()/12) + 1
	for i := 1; i < n; i++ {
		if g.Blocks(a.add(d.mul(float64(i) / float64(n)))) {
			return false
		}
	}
	return true
}

func (b *pilotBrain) step(r *Run) {
	p := r.players["p"]
	if b.idle || p == nil || p.down > 0 {
		return
	}
	b.wait -= tick
	var target *enemy
	for _, e := range r.liveEnemies() {
		if target == nil || e.Pos.dist(p.Pos) < target.Pos.dist(p.Pos) {
			target = e
		}
	}
	if target == nil {
		r.Input("p", Input{T: "mv"})
		return
	}
	to := target.Pos.sub(p.Pos).norm()
	for _, tg := range r.teles {
		will, ok := b.noted[tg.ID]
		if !ok {
			will = b.rng.Float64() < b.dodge
			b.noted[tg.ID] = will
		}
		if !will || tg.Total-tg.T < b.react || !inside(tg, p.Pos, playerRadius+4) {
			continue
		}
		away := p.Pos.sub(vec{tg.X, tg.Y}).norm()
		if tg.Kind == "line" || tg.Kind == "cone" {
			away = vec{-tg.DY, tg.DX} // sidestep a line or a cone
			if away.dot(p.Pos.sub(vec{tg.X, tg.Y})) < 0 {
				away = away.mul(-1)
			}
		}
		if away.len() == 0 {
			away = vec{1, 0}
		}
		r.Input("p", Input{T: "mv", X: away.X, Y: away.Y, FX: to.X, FY: to.Y})
		if p.rollCD <= 0 && tg.T < 0.3 {
			r.Input("p", Input{T: "roll"})
		}
		return
	}
	dist := target.Pos.dist(p.Pos)
	clear := clearShot(r.grid, p.Pos, target.Pos)
	move := vec{}
	if dist > target.R+40 || !clear {
		move = pathStep(r.grid, p.Pos, target.Pos)
	}
	r.Input("p", Input{T: "mv", X: move.X, Y: move.Y, FX: to.X, FY: to.Y})
	if p.charge >= semblanceFull && dist-target.R <= semblanceR {
		r.Input("p", Input{T: "sem"})
	}
	if b.wait > 0 {
		return
	}
	for i, s := range p.Skills {
		reach := meleeRange + playerRadius + target.R
		switch s.Kind {
		case cards.SkillRanged:
			reach = projSpeed * projLife
		case cards.SkillDash:
			reach = dashDistance
		}
		if p.cds[i] <= 0 && dist <= reach && clear && s.Power > 0 {
			r.Input("p", Input{T: "sk", I: i, FX: to.X, FY: to.Y})
			b.wait = b.press
			break
		}
	}
}

// roomResult is how one fight went.
type roomResult struct {
	role       dungeons.Role
	template   string
	difficulty int
	secs       float64
	lost       float64 // share of max health lost, before the clear's heal
	cleared    bool
}

// maxRoomTime stops a fight neither side can finish.
const maxRoomTime = 180.0

// pilotRun plays the floor's fights nearest room first, the boss last.
func pilotRun(f Fighter, floor *dungeons.Floor, pl pilot) (rooms []roomResult, won bool) {
	r := NewRun(f, floor, nil)
	b := &pilotBrain{pilot: pl, rng: rand.New(rand.NewSource(floor.Seed)), noted: map[int]bool{}}
	order := []*dungeons.FloorRoom{}
	for _, fr := range floor.Rooms[1:] {
		if fr.Role == dungeons.RoleFight || fr.Role == dungeons.RoleDust {
			order = append(order, fr)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].Depth < order[j].Depth })
	order = append(order, floor.Rooms[floor.Boss])
	p := r.players["p"]
	for _, fr := range order {
		r.enterRoom(fr.Index, oppDir(faceOfDoor(r, fr.Index)))
		res := roomResult{role: fr.Role, template: fr.Template.Name, difficulty: fr.Template.Difficulty}
		for res.secs < maxRoomTime && !r.Over() && !r.cleared[fr.Index] {
			hp := p.HP
			b.step(r)
			r.Step(tick)
			res.secs += tick
			res.lost += math.Max(0, hp-p.HP) / p.MaxHP
		}
		res.cleared = r.cleared[fr.Index] || r.Won()
		rooms = append(rooms, res)
		if !res.cleared || r.Over() {
			break
		}
		// The walk to the next door: about four seconds of aura regen.
		for range 4 * tickRate {
			p.Move = vec{}
			p.Pos = r.spawnPoint(p)
			r.Step(tick)
		}
	}
	return rooms, r.Won()
}

// balanceTally sums many runs of one kind of player.
type balanceTally struct {
	runs, wins, stuck  int
	fights             int
	fightSecs, fightHP float64
	bosses             int
	bossSecs, bossHP   float64
	runSecs            float64
	diffN              [4]int
	diffSecs, diffHP   [4]float64
	byTemplate         map[string]*[3]float64 // count, seconds, health
	deathsAt           map[string]int
}

func (b *balanceTally) add(rooms []roomResult, won bool) {
	b.runs++
	if won {
		b.wins++
	}
	for _, rr := range rooms {
		b.runSecs += rr.secs
		if rr.secs >= maxRoomTime {
			b.stuck++
		}
		if !rr.cleared {
			b.deathsAt[string(rr.role)]++
		}
		t := b.byTemplate[rr.template]
		if t == nil {
			t = &[3]float64{}
			b.byTemplate[rr.template] = t
		}
		t[0]++
		t[1] += rr.secs
		t[2] += rr.lost
		if rr.role == dungeons.RoleBoss {
			b.bosses++
			b.bossSecs += rr.secs
			b.bossHP += rr.lost
			continue
		}
		b.fights++
		b.fightSecs += rr.secs
		b.fightHP += rr.lost
		b.diffN[rr.difficulty]++
		b.diffSecs[rr.difficulty] += rr.secs
		b.diffHP[rr.difficulty] += rr.lost
	}
}

func (b *balanceTally) String() string {
	avg := func(sum float64, n int) float64 { return sum / math.Max(1, float64(n)) }
	return fmt.Sprintf("wins %d%% of %d, fight %.0fs -%.0f%% hp (d1 %.0fs -%.0f%%, d2 %.0fs -%.0f%%, d3 %.0fs -%.0f%%), boss %.0fs -%.0f%% hp, run %.0fs, stuck %d",
		b.wins*100/b.runs, b.runs, avg(b.fightSecs, b.fights), 100*avg(b.fightHP, b.fights),
		avg(b.diffSecs[1], b.diffN[1]), 100*avg(b.diffHP[1], b.diffN[1]),
		avg(b.diffSecs[2], b.diffN[2]), 100*avg(b.diffHP[2], b.diffN[2]),
		avg(b.diffSecs[3], b.diffN[3]), 100*avg(b.diffHP[3], b.diffN[3]),
		avg(b.bossSecs, b.bosses), 100*avg(b.bossHP, b.bosses), avg(b.runSecs, b.runs), b.stuck)
}

// balanceBuild is a card strength worth balancing for.
type balanceBuild struct {
	name   string
	level  int64
	iv     float64
	rarity int
}

var balanceBuilds = []balanceBuild{
	{"new: level 1, IV 50, rarity 0", 1, 50, 0},
	{"early: level 10, IV 50, rarity 1", 10, 50, 1},
	{"mid: level 20, IV 70, rarity 2", 20, 70, 2},
	{"late: level 60, IV 70, rarity 3", 60, 70, 3},
}

// balanceCards spread over the kits: melee, dash and ranged fighters.
var balanceCards = []string{"ruby", "weiss-schnee", "nora", "adam"}

func tallyRuns(bd balanceBuild, pl pilot, floors int) *balanceTally {
	out := &balanceTally{byTemplate: map[string]*[3]float64{}, deathsAt: map[string]int{}}
	for _, id := range balanceCards {
		for seed := int64(1); seed <= int64(floors); seed++ {
			f := Fighter{PlayerID: "p", Name: "p", Card: cards.Cards[id], Level: bd.level, IV: bd.iv, Rarity: bd.rarity}
			out.add(pilotRun(f, dungeons.GenerateVersion(seed, dungeons.FloorVersion), pl))
		}
	}
	return out
}

// TestDungeonBalance records what a run feels like for players of several
// strengths and skills, so a tuning change shows what it does to win rates
// and fight lengths.
func TestDungeonBalance(t *testing.T) {
	loadCards(t)
	b := rulebook.New()
	for _, bd := range balanceBuilds {
		b.Section(bd.name)
		for _, pl := range []pilot{pilotIdle, pilotBrawler, pilotCasual, pilotSkilled} {
			tl := tallyRuns(bd, pl, 10)
			b.Rule(pl.name, tl)
			t.Logf("%s | %s: %s deaths=%v", bd.name, pl.name, tl, tl.deathsAt)
		}
	}
	rulebook.CheckString(t, "dungeon_balance", b.String())
}
