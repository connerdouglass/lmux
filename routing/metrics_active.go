package routing

import (
	"strconv"

	"github.com/connerdouglass/lmux/metrics"
)

var modelProbeLabelNames = []string{"upstream", "label"}
var limitProbeLabelNames = []string{"upstream", "upstream_model"}

// ActiveMetricLabels lists label sets that should exist after a reload.
type ActiveMetricLabels struct {
	PublicModels    map[string]struct{}
	ModelHealthy    map[string]struct{}
	ModelLoaded     map[string]struct{}
	Limit           map[string]struct{}
	UpstreamRequest map[string]struct{}
}

func CollectActiveMetricLabels(publicModels map[string]Model) ActiveMetricLabels {
	active := ActiveMetricLabels{
		PublicModels:    make(map[string]struct{}, len(publicModels)),
		ModelHealthy:    map[string]struct{}{},
		ModelLoaded:     map[string]struct{}{},
		Limit:           map[string]struct{}{},
		UpstreamRequest: map[string]struct{}{},
	}
	for name := range publicModels {
		active.PublicModels[name] = struct{}{}
		collectModelMetricLabels(publicModels[name], name, &active, map[Model]struct{}{})
	}
	return active
}

func collectModelMetricLabels(
	model Model,
	publicModel string,
	active *ActiveMetricLabels,
	seen map[Model]struct{},
) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if _, ok := model.(*healthyModel); ok {
		upstream, label := modelProbeMetricLabels(model)
		if upstream != MetricsNoUpstream {
			recordProbeLabels(active.ModelHealthy, upstream, label)
		}
	}

	if _, ok := model.(*loadedModel); ok {
		upstream, label := modelProbeMetricLabels(model)
		if upstream != MetricsNoUpstream {
			recordProbeLabels(active.ModelLoaded, upstream, label)
		}
	}

	if lm, ok := model.(*limitModel); ok {
		up, upModel := UpstreamLabels(lm.model)
		recordLimitLabels(active.Limit, up, upModel)
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			collectModelMetricLabels(child, publicModel, active, seen)
		}
	}
}

func recordProbeLabels(active map[string]struct{}, upstream, label string) {
	active[metrics.LabelSetKey(map[string]string{
		"upstream": upstream,
		"label":    label,
	})] = struct{}{}
}

func recordLimitLabels(active map[string]struct{}, upstream, upstreamModel string) {
	active[metrics.LabelSetKey(map[string]string{
		"upstream":       upstream,
		"upstream_model": upstreamModel,
	})] = struct{}{}
}

// HashGeneration returns a short hash label for metrics.
func HashGeneration(generation uint64, configHash string) string {
	if configHash == "" {
		return strconv.FormatUint(generation, 10)
	}
	if len(configHash) > 12 {
		return configHash[:12]
	}
	return configHash
}
