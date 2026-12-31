package routing

// CollectLimitIdentities lists limit() expressions in the active routing graph.
func CollectLimitIdentities(publicModels map[string]Model) map[LimitIdentity]struct{} {
	out := make(map[LimitIdentity]struct{})
	for _, model := range publicModels {
		collectLimitIdentities(model, out, map[Model]struct{}{})
	}
	return out
}

func collectLimitIdentities(model Model, out map[LimitIdentity]struct{}, seen map[Model]struct{}) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if lm, ok := model.(*limitModel); ok {
		id := lm.identity
		if id.PublicModel == "" && id.Path == "" {
			upstream, upstreamModel := UpstreamLabels(lm.model)
			id.Upstream = upstream
			id.UpstreamModel = upstreamModel
		}
		out[id] = struct{}{}
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			collectLimitIdentities(child, out, seen)
		}
	}
}
