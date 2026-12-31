package metrics

import (
	dto "github.com/prometheus/client_model/go"
)

// LimitInflightValue returns the scraped lmux_limit_inflight for a label set.
func LimitInflightValue(model, upstream, upstreamModel string) float64 {
	return limitGaugeValue("lmux_limit_inflight", model, upstream, upstreamModel)
}

// LimitCapacityValue returns the scraped lmux_limit_capacity for a label set.
func LimitCapacityValue(model, upstream, upstreamModel string) float64 {
	return limitGaugeValue("lmux_limit_capacity", model, upstream, upstreamModel)
}

func limitGaugeValue(name, model, upstream, upstreamModel string) float64 {
	metricFamilies, err := Registry.Gather()
	if err != nil {
		return 0
	}
	for _, mf := range metricFamilies {
		if mf.GetName() != name {
			continue
		}
		for _, metric := range mf.GetMetric() {
			if !limitLabelsMatch(metric, model, upstream, upstreamModel) {
				continue
			}
			if g := metric.GetGauge(); g != nil {
				return g.GetValue()
			}
		}
	}
	return 0
}

func limitLabelsMatch(metric *dto.Metric, model, upstream, upstreamModel string) bool {
	labels := map[string]string{}
	for _, pair := range metric.GetLabel() {
		labels[pair.GetName()] = pair.GetValue()
	}
	return labels["model"] == model &&
		labels["upstream"] == upstream &&
		labels["upstream_model"] == upstreamModel
}
