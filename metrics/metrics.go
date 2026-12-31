package metrics

import (
	"net/http"
	"sync"

	"github.com/connerdouglass/lmux/internal/buildinfo"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	registerOnce sync.Once
	// Registry holds all lmux application metrics (separate from the default registerer).
	Registry = prometheus.NewRegistry()
)

// UnknownPublicModel is the model label for requests whose public model is not in config.
const UnknownPublicModel = "_unknown"

// ExportedMetricNames lists Prometheus series names this binary exposes (for dashboard tests).
var ExportedMetricNames = []string{
	"lmux_build_info",
	"lmux_requests_total",
	"lmux_request_duration_seconds",
	"lmux_time_to_first_token_seconds",
	"lmux_upstream_time_to_first_token_seconds",
	"lmux_inflight_requests",
	"lmux_upstream_requests_total",
	"lmux_failovers_total",
	"lmux_limit_inflight",
	"lmux_limit_capacity",
	"lmux_limit_rejections_total",
	"lmux_model_healthy",
	"lmux_model_loaded",
	"lmux_config_reloads_total",
	"lmux_config_last_reload_success_timestamp_seconds",
	"lmux_config_generation",
}

var (
	BuildInfo = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_build_info",
			Help: "Build information for lmux. Always 1.",
		},
		[]string{"version", "commit", "go_version"},
	)

	RequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "lmux_requests_total",
			Help: "Chat completion requests handled by public model and HTTP result status.",
		},
		[]string{"model", "status"},
	)

	RequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "lmux_request_duration_seconds",
			Help:    "End-to-end chat completion time until the response body is fully written.",
			Buckets: prometheus.ExponentialBuckets(0.05, 2, 14),
		},
		[]string{"model"},
	)

	TimeToFirstToken = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "lmux_time_to_first_token_seconds",
			Help: "Time from receiving the client request until the first non-empty streamed model token is sent to the client (streaming only).",
			Buckets: []float64{
				0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 40, 60,
			},
		},
		[]string{"model", "upstream"},
	)

	UpstreamTimeToFirstToken = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name: "lmux_upstream_time_to_first_token_seconds",
			Help: "Time from sending the request to an upstream until its first non-empty streamed model token arrives (streaming only).",
			Buckets: []float64{
				0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 40, 60,
			},
		},
		[]string{"upstream", "upstream_model"},
	)

	InflightRequests = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_inflight_requests",
			Help: "In-flight chat completion requests per public model.",
		},
		[]string{"model"},
	)

	UpstreamRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "lmux_upstream_requests_total",
			Help: "Upstream candidate attempts for routing a chat completion.",
		},
		[]string{"model", "upstream", "upstream_model", "outcome"},
	)

	FailoversTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "lmux_failovers_total",
			Help: "Times lmux moved to the next candidate after a failed attempt.",
		},
		[]string{"model", "from_upstream", "reason"},
	)

	LimitInflight = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_limit_inflight",
			Help: "In-flight requests inside a limit() wrapper.",
		},
		[]string{"upstream", "upstream_model"},
	)

	LimitCapacity = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_limit_capacity",
			Help: "Configured concurrency capacity for a limit() wrapper.",
		},
		[]string{"upstream", "upstream_model"},
	)

	LimitRejectionsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "lmux_limit_rejections_total",
			Help: "Requests rejected because a limit() wrapper had no free slots.",
		},
		[]string{"model", "upstream", "upstream_model"},
	)

	ModelHealthy = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_model_healthy",
			Help: "Whether a model is healthy (1 if healthy, 0 if not)",
		},
		[]string{"upstream", "label"},
	)

	ModelLoaded = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_model_loaded",
			Help: "Whether a model is loaded in its upstream runtime (1 if loaded, 0 if not)",
		},
		[]string{"upstream", "label"},
	)

	ConfigReloadsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "lmux_config_reloads_total",
			Help: "Configuration reload attempts.",
		},
		[]string{"result"},
	)

	ConfigLastReloadSuccess = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "lmux_config_last_reload_success_timestamp_seconds",
			Help: "Unix timestamp of the last successful configuration reload.",
		},
	)

	ConfigGeneration = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "lmux_config_generation",
			Help: "Active configuration generation number.",
		},
		[]string{"config_hash"},
	)
)

// RegisterMetrics registers lmux and standard process/runtime collectors.
func RegisterMetrics() {
	registerOnce.Do(func() {
		Registry.MustRegister(
			BuildInfo,
			RequestsTotal,
			RequestDuration,
			TimeToFirstToken,
			UpstreamTimeToFirstToken,
			InflightRequests,
			UpstreamRequestsTotal,
			FailoversTotal,
			LimitInflight,
			LimitCapacity,
			LimitRejectionsTotal,
			ModelHealthy,
			ModelLoaded,
			ConfigReloadsTotal,
			ConfigLastReloadSuccess,
			ConfigGeneration,
			collectors.NewGoCollector(),
			collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		)

		BuildInfo.WithLabelValues(
			buildinfo.Version,
			buildinfo.Commit,
			buildinfo.GoVersion(),
		).Set(1)
	})
}

// Handler exposes lmux metrics for scraping.
func Handler() http.Handler {
	return promhttp.HandlerFor(Registry, promhttp.HandlerOpts{})
}
