package routing

import "strconv"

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

	upstream, label := modelProbeMetricLabels(model)
	if upstream != MetricsNoUpstream {
		active.ModelHealthy[joinLabels(upstream, label)] = struct{}{}
		active.ModelLoaded[joinLabels(upstream, label)] = struct{}{}
	}

	if lm, ok := model.(*limitModel); ok {
		up, upModel := UpstreamLabels(lm.model)
		active.Limit[joinLabels(up, upModel)] = struct{}{}
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			collectModelMetricLabels(child, publicModel, active, seen)
		}
	}
}

func joinLabels(parts ...string) string {
	out := ""
	for i, part := range parts {
		if i > 0 {
			out += "\x00"
		}
		out += part
	}
	return out
}

// LimitLabelKey returns the limit gauge key for upstream labels.
func LimitLabelKey(upstream, upstreamModel string) string {
	return joinLabels(upstream, upstreamModel)
}

// PublicModelLabel returns a stable map key for pruning.
func PublicModelLabel(model string) string {
	return model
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
