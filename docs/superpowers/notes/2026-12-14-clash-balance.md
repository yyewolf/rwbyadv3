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
duelsim matrix --policy clash --characters -n 100 --clash-bonus 20    # also 15, 10, 0
```

`--no-clash` empties `Beats`, so no clash happens. Delta for a matchup is
|row win % with clash - row win % without|. Spec acceptance: max <= 15 points,
median < 8.

## Results

| bonus | max delta | median | mean | matchups over 15 points |
|------:|----------:|-------:|-----:|------------------------:|
| 20 (default) | 64 | 6 | 9.0 | 21.2% |
| 15 | 63 | 5 | 7.7 | 16.1% |
| 10 | 58 | 4 | 6.6 | 11.7% |
| 0 (first strike only) | 38 | 3 | 4.4 | 5.0% |

The median passes at every bonus. The max fails at every bonus, including 0,
so no value among 20, 15 and 10 passes and `DefaultRules().Clash.BonusPct`
stays at 20 (no golden change). The large deltas are not run noise: octavia-ember
vs neptune-vasilias at -n 2000 gives 84.2% with the default clash and 28.4%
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

The bonus is not the main lever: with a 0% bonus the max is still 38, so the
first strike (the clash winner acts first) and which attack types a card owns
decide the outliers. The big movers are cards whose attack types cover the
counter wheel (cinder-fall, octavia-ember) against cards that lack types.
Lowering the bonus shrinks the spread (mean 9.0 to 6.6 at 10) but cannot meet
the max target; that needs a change to first strike or to the card attack
types, which is a design decision, not a bonus value.

## Chosen bonus

20 (unchanged). No candidate passes the max criterion; the median criterion
passes at all of them.
