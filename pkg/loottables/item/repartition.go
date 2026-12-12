package item

import (
	"math/rand"
)

func RepartitionUniform[I Integer](min, max I) func(*rand.Rand) I {
	return func(r *rand.Rand) I {
		return min + I(r.Intn(int(max-min+1)))
	}
}

func RepartitionGaussian[I Integer](mean, stdDev I) func(*rand.Rand) I {
	return func(r *rand.Rand) I {
		return mean + I(r.NormFloat64()*float64(stdDev))
	}
}

func RepartitionLinear[I Integer](min, max I) func(*rand.Rand) I {
	return func(r *rand.Rand) I {
		return min + I(r.Float64()*float64(max-min+1))
	}
}

func RepartitionExponential[I Integer](lambda float64) func(*rand.Rand) I {
	return func(r *rand.Rand) I {
		return I(r.ExpFloat64() / lambda)
	}
}
