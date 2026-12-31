package server

import (
	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

func prunePublicModelGauges(active map[string]struct{}) {
	metrics.PruneGaugeVec(metrics.InflightRequests, active, func(labels []string) string {
		if len(labels) == 0 {
			return ""
		}
		return labels[0]
	})
}

func pruneModelGauges(active routing.ActiveMetricLabels) {
	metrics.PruneGaugeVec(metrics.ModelHealthy, active.ModelHealthy, func(labels []string) string {
		return joinMetricKey(labels...)
	})
	metrics.PruneGaugeVec(metrics.ModelLoaded, active.ModelLoaded, func(labels []string) string {
		return joinMetricKey(labels...)
	})
}

func pruneLimitGauges(active routing.ActiveMetricLabels) {
	metrics.PruneGaugeVec(metrics.LimitInflight, active.Limit, func(labels []string) string {
		return joinMetricKey(labels...)
	})
	metrics.PruneGaugeVec(metrics.LimitCapacity, active.Limit, func(labels []string) string {
		return joinMetricKey(labels...)
	})
}

func setConfigGenerationGauge(number uint64, configHash string) {
	hash := routing.HashGeneration(number, configHash)
	active := map[string]struct{}{hash: {}}
	metrics.PruneGaugeVec(metrics.ConfigGeneration, active, func(labels []string) string {
		if len(labels) == 0 {
			return ""
		}
		return labels[0]
	})
	metrics.ConfigGeneration.WithLabelValues(hash).Set(float64(number))
}

func joinMetricKey(parts ...string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += "\x00"
		}
		out += part
	}
	return out
}
