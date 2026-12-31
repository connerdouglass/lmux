package server

import (
	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

func prunePublicModelGauges(active map[string]struct{}) {
	metrics.PruneGaugeVec(metrics.InflightRequests, []string{"model"}, active)
}

func pruneModelGauges(active routing.ActiveMetricLabels) {
	metrics.PruneGaugeVec(metrics.ModelHealthy, []string{"upstream", "label"}, active.ModelHealthy)
	metrics.PruneGaugeVec(metrics.ModelLoaded, []string{"upstream", "label"}, active.ModelLoaded)
}

func pruneLimitGauges(active routing.ActiveMetricLabels, limitRegistry *routing.LimitRegistry) {
	keys := active.Limit
	if limitRegistry != nil {
		keys = limitRegistry.LimitMetricKeys(active.Limit)
	}
	metrics.PruneGaugeVec(metrics.LimitInflight, []string{"upstream", "upstream_model"}, keys)
	metrics.PruneGaugeVec(metrics.LimitCapacity, []string{"upstream", "upstream_model"}, keys)
}

func setConfigGenerationGauge(number uint64, configHash string) {
	hash := routing.HashGeneration(number, configHash)
	active := map[string]struct{}{
		metrics.LabelSetKey(map[string]string{"config_hash": hash}): {},
	}
	metrics.PruneGaugeVec(metrics.ConfigGeneration, []string{"config_hash"}, active)
	metrics.ConfigGeneration.WithLabelValues(hash).Set(float64(number))
}
