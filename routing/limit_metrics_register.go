package routing

import (
	"github.com/connerdouglass/lmux/metrics"
)

// RegisterLimitSources registers limit() wrappers in public models for metrics export.
func RegisterLimitSources(publicModels map[string]Model) {
	for publicModel, model := range publicModels {
		registerLimitSourcesWalk(model, publicModel, map[Model]struct{}{})
	}
}

// SetLimitSourcesActive toggles capacity export for limits under public models.
func SetLimitSourcesActive(publicModels map[string]Model, active bool) {
	for publicModel, model := range publicModels {
		setLimitSourcesActiveWalk(model, publicModel, active, map[Model]struct{}{})
	}
}

// UnregisterLimitSources removes drained limit wrappers from metrics export.
func UnregisterLimitSources(publicModels map[string]Model) {
	for publicModel, model := range publicModels {
		unregisterLimitSourcesWalk(model, publicModel, map[Model]struct{}{})
	}
}

func registerLimitSourcesWalk(
	model Model,
	publicModel string,
	seen map[Model]struct{},
) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if lm, ok := model.(*limitModel); ok {
		lm.registerMetricSource(publicModel, true)
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			registerLimitSourcesWalk(child, publicModel, seen)
		}
	}
}

func setLimitSourcesActiveWalk(
	model Model,
	publicModel string,
	active bool,
	seen map[Model]struct{},
) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if lm, ok := model.(*limitModel); ok {
		if lm.metricSource != nil {
			lm.metricSource.SetActive(active)
		}
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			setLimitSourcesActiveWalk(child, publicModel, active, seen)
		}
	}
}

func unregisterLimitSourcesWalk(
	model Model,
	publicModel string,
	seen map[Model]struct{},
) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if lm, ok := model.(*limitModel); ok {
		if lm.metricSource != nil {
			metrics.LimitSources.Unregister(lm.metricSource)
			lm.metricSource = nil
		}
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			unregisterLimitSourcesWalk(child, publicModel, seen)
		}
	}
}
