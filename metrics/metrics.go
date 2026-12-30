package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	ModelHealthy = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_model_healthy",
			Help: "Whether a model is healthy (1 if healthy, 0 if not)",
		},
		[]string{"label"},
	)
)

// RegisterMetrics registers all the default metrics with the prometheus registry.
func RegisterMetrics() {
	prometheus.MustRegister(
		ModelHealthy,
	)
}
