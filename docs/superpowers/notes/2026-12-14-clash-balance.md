# Clash balance check

Measured with `duelsim` on 2026-12-14: how much the clash (damage bonus plus
first strike) moves win rates when both sides play the `clash` policy.

## Method

Character cards only (type not Grimm): 184 cards, skins counted as separate
cards, 33,672 ordered matchups. Full matrix, no sampling (about 2 minutes a run).
Same seeds in every run (1..100 per matchup, sides alternating).

```
go build -o $HOME/.cache/gotmp/duelsim ./cmd/duelsim
duelsim matrix --policy clash --characters -n 100 --no-clash          # baseline
duelsim matrix --policy clash --characters -n 100 --first-strike --clash-bonus 20    # also 15, 10, 0
```

`--no-clash` empties `Beats`, so no clash happens. Delta for a matchup is
|row win % with clash - row win % without|. Spec acceptance: max <= 15 points,
median < 8.

## Results

| bonus | max delta | median | mean | matchups over 15 points |
|------:|----------:|-------:|-----:|------------------------:|
| 20 (then default) | 64 | 6 | 9.0 | 21.2% |
| 15 | 63 | 5 | 7.7 | 16.1% |
| 10 | 58 | 4 | 6.6 | 11.7% |
| 0 (first strike only) | 38 | 3 | 4.4 | 5.0% |

The median passes at every bonus. The max fails at every bonus, including 0,
so no value among 20, 15 and 10 passes and `DefaultRules().Clash.BonusPct`
was left at 20 when these runs were made. The large deltas are not run noise: octavia-ember
vs neptune-vasilias at -n 2000 gives 84.2% with the clash (bonus 20, first strike) and 28.4%
without.

## Ten largest movers at bonus 20

Skin variants of the same two cards move together and are listed once.

| row | column | with clash | without | delta |
|-----|--------|-----------:|--------:|------:|
| octavia-ember/summer | neptune-vasilias/halloween | 90% | 26% | 64 |
| cinder-fall/summer | qrow-branwen | 91% | 27% | 64 |
| neptune-vasilias/halloween | octavia-ember/summer | 14% | 77% | 63 |
| penny-polendina/xmas | cinder-fall/summer | 22% | 84% | 62 |
| cinder-fall/summer | penny-polendina/xmas | 80% | 20% | 60 |
| ruby/summer | cinder-fall/summer | 29% | 85% | 56 |
| cinder-fall/summer | ruby/summer | 71% | 15% | 56 |
| penny-polendina/xmas | peter-port | 3% | 58% | 55 |
| emerald-sustrai/summer | cinder-fall/summer | 27% | 81% | 54 |
| cinder-fall/summer | emerald-sustrai/summer | 76% | 22% | 54 |

## Reading

Both levers matter and they combine. Removing the bonus (20 to 0, first strike
kept) takes the max from 64 to 38, the mean from 9.0 to 4.4 and the over-15
share from 21% to 5%. Removing first strike (bonus 20 kept) takes the max from
64 to 47, the mean from 9.0 to 6.5 and the over-15 share from 21% to 10%. The
bonus is the larger of the two. The big movers are cards whose attack types
cover the counter wheel (cinder-fall, octavia-ember) against cards that lack
types, so no value of either lever alone reaches max <= 15.

## Follow-up: first strike, a mixed policy and type coverage

Same matrix as above (184 characters, 33,672 matchups, -n 100, same seeds),
with `--first-strike=false` (clash winner no longer acts first). Max, median and
mean are in points of win %; "over 15" is the share of matchups above 15.

### Clash policy on both sides, baseline `--no-clash`

| rules | max | median | mean | over 15 |
|-------|----:|-------:|-----:|--------:|
| bonus 20, first strike (default) | 64 | 6.0 | 9.0 | 21.2% |
| bonus 10, first strike | 58 | 4.0 | 6.6 | 11.7% |
| bonus 0, first strike only | 38 | 3.0 | 4.4 | 5.0% |
| bonus 20, no first strike | 47 | 5.0 | 6.5 | 10.2% |
| bonus 10, no first strike | 35 | 3.0 | 4.1 | 2.8% |

### Mixed policy (half clash counter-pick, half greedy)

Baseline is `--policy mixed --no-clash`. With no clash the counter-pick still
runs but has nothing to counter, so the baseline is effectively greedy.

| rules | max | median | mean | over 15 |
|-------|----:|-------:|-----:|--------:|
| bonus 20, first strike (default) | 64 | 6.0 | 8.9 | 20.1% |
| bonus 10, no first strike | 35 | 2.0 | 3.7 | 2.0% |

Playing the counter only half the time barely changes the default's spread:
the outliers do not depend on a perfect reader.

### Type coverage

Distinct clash types per character card, ignoring none: 54 cards have 1, 117
have 2, 13 have 3. All 54 single-type cards are melee only. The two-type
cards are 88 melee and ranged and 29 dash and melee; the three-type cards have
all of dash, melee and ranged.

Mean and max delta at the default (bonus 20, first strike), by the two cards'
type counts:

| row types | column types | matchups | mean | max |
|----------:|-------------:|---------:|-----:|----:|
| 1 | 1 | 2,862 | 0.0 | 0 |
| 1 | 2 | 6,318 | 10.9 | 63 |
| 2 | 1 | 6,318 | 11.0 | 64 |
| 2 | 2 | 13,572 | 9.5 | 64 |
| 1 | 3 | 702 | 6.8 | 27 |
| 3 | 1 | 702 | 6.9 | 27 |
| 2 | 3 | 1,521 | 8.7 | 56 |
| 3 | 2 | 1,521 | 8.8 | 56 |
| 3 | 3 | 156 | 4.9 | 19 |

Of the 200 largest deltas, 96 are two-type vs two-type (melee and ranged on
both sides), 92 are one-type vs two-type, 12 involve a three-type card. Of the
ten movers listed above, 8 are melee/ranged against melee/ranged and 2 are
mono-melee against melee/ranged. Mono vs mono never moves (melee does not beat
melee). Only 3-type vs 3-type stays under 15 (max 19).

### Options

- Drop first strike. Alone it cuts the max from 64 to 47 at bonus 20 and to 35
  at bonus 10, and the over-15 share from 21% to 10% and 3%.
- Lower the bonus. With first strike kept, the max is 58 at 10 and 38 at 0, and
  the over-15 share 11.7% and 5.0%. Alone this is the stronger lever; the two
  combine (bonus 10 without first strike is the best measured).
- Even with first strike off and bonus 10 the max is 35, so a hard max <= 15
  needs the card data too: most of the wheel is melee and ranged (melee beats
  dash, ranged beats melee, dash beats ranged), with dash on only 42 cards, so a
  melee/ranged pair is decided by who holds the one winning type. Giving more
  cards a dash attack, or relaxing the max criterion to a share-over-15 target,
  are the alternatives.
- The mixed policy gives the same picture, so the result does not rest on a
  perfect counter-player.

## Decision

The measurements above were taken on the first-strike-on, bonus-20 defaults.
`DefaultRules().Clash` is now no first strike and a 10% bonus (the best option
measured: max 35, median 3, 2.8% of matchups over 15), pending owner
confirmation. The remaining outliers come from the type data: dash is rare, so
ranged dominates melee/ranged cards. That is a card-data follow-up, not a
rules one. The rulebook goldens were regenerated. Use `--first-strike` (or
`--first-strike=false`) and `--clash-bonus N` to rerun the other settings.

## Follow-up: type spread (#125)

The card data now gives every character all three types through `clash:`
overrides on 122 attacks of 87 cards (`kind`, the arena behavior, is
untouched). Jaune keeps dash and melee: three attacks, no ranged weapon.
Supply went from melee 534, ranged 120, dash 50 to melee 323, ranged 195,
dash 186; 175 of 178 characters have all three types, the 3 Jaunes two.

Same matrix (178 characters at the time, 31,506 matchups, -n 100, defaults:
bonus 10, no first strike). Per card effect is a card's mean signed win %
change from the clash over all its matchups.

| policy | data | max | median | mean | over 15 | per card effect sd | cards over ±5 |
|--------|------|----:|-------:|-----:|--------:|-------------------:|--------------:|
| clash | before | 35 | 3 | 4.2 | 2.8% | 2.47 | 8 |
| clash | after | 40 | 4 | 5.0 | 4.1% | 2.38 | 9 |
| mixed | before | 35 | 2 | 3.8 | 2.0% | 2.34 | 7 |
| mixed | after | 33 | 3 | 4.1 | 1.8% | 1.45 | 0 |

With everyone holding a counter, the clash moves more matchups a little: the
perfect reader (clash policy) gives up power to play the counter every turn,
so its swing grows. Fairness improves where it matters: under the mixed
policy no card gains or loses more than 5 points from the clash any more
(cinder-fall was +7.5, marrow-amin +7.6), and the spread of per card effects
drops by a third. The weakest remaining are sunset-phoe and scarlet-david
(about -5 mixed, -9 and -6 under the perfect reader), whose counters sit on
their weaker attacks.
