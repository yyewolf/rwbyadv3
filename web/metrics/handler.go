package metrics

import (
	"context"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

var (
	CommandsProcessed = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "rwby_processed_commands_total",
			Help: "The total number of processed commands",
		},
		[]string{
			"user_id",
			"command",
			"guild_id",
			"channel_id",
		},
	)
)

func AliveCardsGauge(deps *deps.Deps) func() float64 {
	return func() float64 {
		amount, err := deps.DB.Cards.Count(context.Background())
		if err != nil {
			return 0
		}
		return float64(amount)
	}
}

// NewMetricsHandler serves the Prometheus metrics at prefix/.
func NewMetricsHandler(deps *deps.Deps, mux *http.ServeMux, prefix string) {
	mux.Handle(prefix+"/{$}", promhttp.Handler())

	// Register funcs
	promauto.NewGaugeFunc(
		prometheus.GaugeOpts{
			Name: "rwby_cards_alive_total",
			Help: "The total number of alive cards",
		},
		AliveCardsGauge(deps),
	)
}
