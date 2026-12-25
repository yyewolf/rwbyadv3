package loottables

import "math/rand"

// The distributions below shape an item's amount (WithDistribution).

// Uniform draws evenly over [min, max].
func Uniform(min, max int) func(*rand.Rand) int {
	return func(r *rand.Rand) int {
		return min + r.Intn(max-min+1)
	}
}

// Gaussian draws around mean with the given standard deviation.
func Gaussian(mean, stdDev int) func(*rand.Rand) int {
	return func(r *rand.Rand) int {
		return mean + int(r.NormFloat64()*float64(stdDev))
	}
}

// Linear draws evenly over [min, max] from a float, so it spends one
// Float64 where Uniform spends one Intn.
func Linear(min, max int) func(*rand.Rand) int {
	return func(r *rand.Rand) int {
		return min + int(r.Float64()*float64(max-min+1))
	}
}

// Exponential draws from an exponential distribution of rate lambda: most
// draws are small, a few are large.
func Exponential(lambda float64) func(*rand.Rand) int {
	return func(r *rand.Rand) int {
		return int(r.ExpFloat64() / lambda)
	}
}
