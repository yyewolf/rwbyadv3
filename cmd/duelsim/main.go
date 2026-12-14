// Command duelsim drives the duel engine from the command line: one fight
// with the full event log, head-to-head benchmarks, a win-rate matrix over
// every card, and the load-time check.
//
// From the repository root, run for example
//
//	go run ./cmd/duelsim fight ruby nora --seed 1
//	go run ./cmd/duelsim bench ruby nora -n 10000 --policy greedy
//	go run ./cmd/duelsim matrix -n 1000
//	go run ./cmd/duelsim check
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"sort"

	"github.com/yyewolf/rwbyadv3/internal/cards"
	"github.com/yyewolf/rwbyadv3/internal/duel"
)

const defaultPolicy = "greedy"

const usageText = `duelsim [--cards cards/yml] [--level 10 --iv 50 --rarity 0 --buffs 0] <command>

  fight <a> <b> [--seed 1] [--policy greedy]   one fight, prints every event, then the result
  bench <a> <b> [-n 10000] [--policy greedy]   win % per side, draw %, average turns, damage share by Source per side
  matrix [-n 1000] [--policy greedy]           table of row-vs-column win % for every card
  check                                        duel.Check; exit status 1 on failure

Policies: random, greedy, clash (counters the opponent's likely clash type),
mixed (clash or greedy, half each).
fight, bench and matrix take [--clash-bonus N] [--no-clash] [--no-first-strike] to change the
clash rules; matrix takes [--characters] [--sample K] to skip Grimm and face
a seeded sample of K cards. Benches use seeds 1..n; a fight's policy rng is
seeded with seed+1000000, separate from the fight's rng, and the fighters'
sides alternate between even and odd seeds.`

// simOpts are the global fighter options shared by every command.
type simOpts struct {
	cardsDir string
	level    int64
	iv       float64
	rarity   int
	buffs    int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

// run parses the global flags, dispatches to one command and returns the
// process exit status.
func run(args []string, stdout io.Writer) int {
	errOut := os.Stderr

	globals := flag.NewFlagSet("duelsim", flag.ContinueOnError)
	globals.SetOutput(errOut)
	globals.Usage = func() { fmt.Fprintln(errOut, usageText) }

	opts := simOpts{}
	globals.StringVar(&opts.cardsDir, "cards", "cards/yml", "card directory")
	globals.Int64Var(&opts.level, "level", 10, "fighter level")
	globals.Float64Var(&opts.iv, "iv", 50, "fighter IV")
	globals.IntVar(&opts.rarity, "rarity", 0, "fighter rarity")
	globals.IntVar(&opts.buffs, "buffs", 0, "fighter buffs")

	if err := globals.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	rest := globals.Args()
	if len(rest) == 0 {
		globals.Usage()
		return 2
	}

	switch rest[0] {
	case "fight":
		return runFight(rest[1:], opts, stdout, errOut)
	case "bench":
		return runBench(rest[1:], opts, stdout, errOut)
	case "matrix":
		return runMatrix(rest[1:], opts, stdout, errOut)
	case "check":
		return runCheck(rest[1:], opts, stdout, errOut)
	default:
		fmt.Fprintf(errOut, "duelsim: unknown command %q\n", rest[0])
		globals.Usage()
		return 2
	}
}

// clashFlags are the flags that change the clash rules of a run.
type clashFlags struct {
	bonus   *int
	noClash *bool
	noFirst *bool
}

func addClashFlags(fs *flag.FlagSet) clashFlags {
	return clashFlags{
		bonus:   fs.Int("clash-bonus", duel.DefaultRules().Clash.BonusPct, "clash damage bonus in percent"),
		noClash: fs.Bool("no-clash", false, "play without clashes"),
		noFirst: fs.Bool("no-first-strike", false, "the clash winner does not act first"),
	}
}

// rules is the default rules with the flags applied.
func (c clashFlags) rules() duel.Rules {
	r := duel.DefaultRules()
	r.Clash.BonusPct = *c.bonus
	if *c.noFirst {
		r.Clash.FirstStrike = false
	}
	if *c.noClash {
		r.Clash.Beats = nil
	}
	return r
}

// parseFlags parses one command's flags, which may appear before, between or
// after its positional arguments (stdlib flag stops at the first non-flag),
// and returns the positionals in order.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			return nil, err
		}
		left := fs.Args()
		if len(left) == 0 {
			return positional, nil
		}
		positional = append(positional, left[0])
		rest = left[1:]
	}
}

// runFight plays one fight and prints every event, then the result.
func runFight(args []string, opts simOpts, stdout, errOut io.Writer) int {
	fs := flag.NewFlagSet("duelsim fight", flag.ContinueOnError)
	fs.SetOutput(errOut)
	seed := fs.Uint64("seed", 1, "fight seed")
	policyName := fs.String("policy", defaultPolicy, "move policy: random, greedy, clash or mixed")
	cf := addClashFlags(fs)
	positional, err := parseFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(positional) != 2 {
		fmt.Fprintln(errOut, "usage: duelsim fight <a> <b> [--seed 1] [--policy greedy]")
		return 2
	}

	cs, lib, err := loadCardsAndLib(opts.cardsDir)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	cardA, err := findCard(cs, positional[0])
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	cardB, err := findCard(cs, positional[1])
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	policy, err := newPolicy(*policyName, cardA, cardB, cf.rules())
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 2
	}

	fa, fb, err := buildFighters(lib, opts, cardA, cardB)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	f, err := duel.New(fa, fb, *seed, cf.rules())
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}

	names := [2]string{cardA.ID, cardB.ID}
	printFightHeader(stdout, names, fa, fb, *seed, *policyName, opts)

	rng := rand.New(rand.NewPCG(*seed+1_000_000, *seed+1_000_000))
	res, err := playFight(f, policy, rng, func(evs []duel.Event) {
		for _, ev := range evs {
			renderEvent(stdout, ev, names)
		}
	})
	renderResult(stdout, res, names)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: seed %d: %v\n", *seed, err)
		return 1
	}
	return 0
}

// runBench plays n fights between two cards and prints win % per side, draw
// %, average turns and each side's damage taken by source.
func runBench(args []string, opts simOpts, stdout, errOut io.Writer) int {
	fs := flag.NewFlagSet("duelsim bench", flag.ContinueOnError)
	fs.SetOutput(errOut)
	n := fs.Int("n", 10000, "number of fights")
	policyName := fs.String("policy", defaultPolicy, "move policy: random, greedy, clash or mixed")
	cf := addClashFlags(fs)
	positional, err := parseFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(positional) != 2 {
		fmt.Fprintln(errOut, "usage: duelsim bench <a> <b> [-n 10000] [--policy greedy]")
		return 2
	}
	if *n < 1 {
		fmt.Fprintln(errOut, "duelsim bench: -n must be at least 1")
		return 2
	}

	cs, lib, err := loadCardsAndLib(opts.cardsDir)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	cardA, err := findCard(cs, positional[0])
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	cardB, err := findCard(cs, positional[1])
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	policy, err := newPolicy(*policyName, cardA, cardB, cf.rules())
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 2
	}

	fa, fb, err := buildFighters(lib, opts, cardA, cardB)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}

	names := [2]string{cardA.ID, cardB.ID}
	res, err := runPair(fa, fb, policy, cf.rules(), *n)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	renderBench(stdout, res, names, *n, *policyName, opts)
	return 0
}

// runMatrix plays every ordered pair of cards and prints the win-rate table.
func runMatrix(args []string, opts simOpts, stdout, errOut io.Writer) int {
	fs := flag.NewFlagSet("duelsim matrix", flag.ContinueOnError)
	fs.SetOutput(errOut)
	n := fs.Int("n", 1000, "fights per matchup")
	policyName := fs.String("policy", defaultPolicy, "move policy: random, greedy, clash or mixed")
	cf := addClashFlags(fs)
	characters := fs.Bool("characters", false, "skip Grimm cards")
	sample := fs.Int("sample", 0, "face only a seeded sample of this many cards (0 for all)")
	positional, err := parseFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(errOut, "usage: duelsim matrix [-n 1000] [--policy greedy] [--characters] [--sample K]")
		return 2
	}
	if *n < 1 {
		fmt.Fprintln(errOut, "duelsim matrix: -n must be at least 1")
		return 2
	}

	cs, lib, err := loadCardsAndLib(opts.cardsDir)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	ids := make([]string, 0, len(cs))
	for id, c := range cs {
		if *characters && c.Type == cards.CardTypeGrimm {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)

	// Every row card faces the columns: all cards, or a seeded sample.
	cols := ids
	if *sample > 0 && *sample < len(ids) {
		rng := rand.New(rand.NewPCG(1, 1))
		cols = make([]string, len(ids))
		copy(cols, ids)
		rng.Shuffle(len(cols), func(i, j int) { cols[i], cols[j] = cols[j], cols[i] })
		cols = cols[:*sample]
		sort.Strings(cols)
	}

	rules := cf.rules()
	fighters := make(map[string]duel.Fighter, len(ids))
	for _, id := range ids {
		f, err := lib.Fighter(id, cards.ComputeStats(cs[id], opts.level, opts.iv, opts.rarity, opts.buffs))
		if err != nil {
			fmt.Fprintf(errOut, "duelsim: %v\n", err)
			return 1
		}
		fighters[id] = f
	}

	// cells[i][j] is the share of fights card ids[i] wins against cols[j].
	cells := make([][]float64, len(ids))
	for i, row := range ids {
		cells[i] = make([]float64, len(cols))
		for j, col := range cols {
			if row == col {
				continue
			}
			policy, err := newPolicy(*policyName, cs[row], cs[col], rules)
			if err != nil {
				fmt.Fprintf(errOut, "duelsim: %v\n", err)
				return 2
			}
			res, err := runPair(fighters[row], fighters[col], policy, rules, *n)
			if err != nil {
				fmt.Fprintf(errOut, "duelsim: %v\n", err)
				return 1
			}
			cells[i][j] = 100 * float64(res.wins[0]) / float64(*n)
		}
	}
	renderMatrix(stdout, ids, cols, cells, *n, *policyName, rules, opts)
	return 0
}

// runCheck loads the cards and runs duel.Check, the load-time validation and
// per-card smoke tests.
func runCheck(args []string, opts simOpts, stdout, errOut io.Writer) int {
	fs := flag.NewFlagSet("duelsim check", flag.ContinueOnError)
	fs.SetOutput(errOut)
	positional, err := parseFlags(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(errOut, "usage: duelsim check")
		return 2
	}

	cs, err := cards.LoadCards(opts.cardsDir)
	if err != nil {
		fmt.Fprintf(errOut, "duelsim: %v\n", err)
		return 1
	}
	if err := duel.Check(cs, duel.DefaultRules()); err != nil {
		fmt.Fprintf(stdout, "check failed:\n%v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "check ok: %d cards\n", len(cs))
	return 0
}

// loadCardsAndLib loads every card in the directory and compiles its library.
func loadCardsAndLib(dir string) (map[string]*cards.Card, *duel.Library, error) {
	cs, err := cards.LoadCards(dir)
	if err != nil {
		return nil, nil, err
	}
	lib, err := duel.NewLibrary(cs, duel.DefaultRules())
	if err != nil {
		return nil, nil, err
	}
	return cs, lib, nil
}

// findCard looks one card up by id.
func findCard(cs map[string]*cards.Card, id string) (*cards.Card, error) {
	card, ok := cs[id]
	if !ok {
		return nil, fmt.Errorf("unknown card %q", id)
	}
	return card, nil
}

// buildFighters computes each card's stats through the bot's stats function
// and builds its fighters.
func buildFighters(lib *duel.Library, opts simOpts, cardA, cardB *cards.Card) (duel.Fighter, duel.Fighter, error) {
	fa, err := lib.Fighter(cardA.ID, cards.ComputeStats(cardA, opts.level, opts.iv, opts.rarity, opts.buffs))
	if err != nil {
		return duel.Fighter{}, duel.Fighter{}, err
	}
	fb, err := lib.Fighter(cardB.ID, cards.ComputeStats(cardB, opts.level, opts.iv, opts.rarity, opts.buffs))
	if err != nil {
		return duel.Fighter{}, duel.Fighter{}, err
	}
	return fa, fb, nil
}

// pairResult sums one pair's fights, indexed by the named cards: index 0 is
// the first card as given on the command line, 1 the second.
type pairResult struct {
	wins    [2]int
	draws   int
	turnSum int
	taken   [2]map[string]int // damage received, summed by event Source
}

// runPair plays n fights between two fighters with seeds 1..n. The fighters'
// sides alternate between even and odd seeds, so being side 0 is no
// advantage. A fight's policy rng is seeded with seed+1000000, separate from
// the fight's own rng.
func runPair(fa, fb duel.Fighter, policy Policy, rules duel.Rules, n int) (pairResult, error) {
	var res pairResult
	res.taken = [2]map[string]int{{}, {}}
	for i := 1; i <= n; i++ {
		seed := uint64(i)
		a, b, ai, bi := fa, fb, 0, 1
		if seed%2 == 1 {
			a, b, ai, bi = fb, fa, 1, 0
		}
		f, err := duel.New(a, b, seed, rules)
		if err != nil {
			return pairResult{}, fmt.Errorf("seed %d: %w", seed, err)
		}
		taken := [2]map[string]int{{}, {}}
		out, err := playFight(f, policy, rand.New(rand.NewPCG(seed+1_000_000, seed+1_000_000)), func(evs []duel.Event) {
			for _, ev := range evs {
				if ev.Kind == duel.EventDamage {
					taken[ev.Target][ev.Source] += ev.Amount
				}
			}
		})
		if err != nil {
			return pairResult{}, fmt.Errorf("seed %d: %w", seed, err)
		}
		switch out.Winner {
		case 0:
			res.wins[ai]++
		case 1:
			res.wins[bi]++
		default:
			res.draws++
		}
		res.turnSum += out.Turns
		mergeInto(res.taken[ai], taken[0])
		mergeInto(res.taken[bi], taken[1])
	}
	return res, nil
}

func mergeInto(dst, src map[string]int) {
	for k, v := range src {
		dst[k] += v
	}
}

// playFight runs one fight to its end, feeding the policy both sides and one
// shared rng, and hands each turn's events to onTurn as they resolve.
func playFight(f *duel.Fight, policy Policy, rng *rand.Rand, onTurn func([]duel.Event)) (duel.Result, error) {
	for {
		a := policy(f, duel.SideA, rng)
		b := policy(f, duel.SideB, rng)
		events, err := f.Resolve(a, b)
		if onTurn != nil && len(events) > 0 {
			onTurn(events)
		}
		res, over := f.Result()
		if over {
			return res, err
		}
		if err != nil {
			// A script error always ends the fight; this cannot happen.
			return duel.Result{}, err
		}
	}
}
