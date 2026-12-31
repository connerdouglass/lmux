package routing

import "sync"

type healthKey struct {
	upstream string
	label    string
}

// HealthRegistry carries last-known healthy() state across hot reloads.
type HealthRegistry struct {
	mu     sync.RWMutex
	states map[healthKey]bool
}

// NewHealthRegistry returns an empty health registry.
func NewHealthRegistry() *HealthRegistry {
	return &HealthRegistry{
		states: make(map[healthKey]bool),
	}
}

func healthKeyFor(model Model) healthKey {
	upstream, label := modelProbeMetricLabels(model)
	return healthKey{upstream: upstream, label: label}
}

// Seed returns a seeded health value when one is known.
func (r *HealthRegistry) Seed(model Model) (healthy bool, ok bool) {
	if r == nil {
		return false, false
	}
	key := healthKeyFor(model)
	r.mu.RLock()
	defer r.mu.RUnlock()
	healthy, ok = r.states[key]
	return healthy, ok
}

// Record stores the latest health for a model.
func (r *HealthRegistry) Record(model Model, healthy bool) {
	if r == nil {
		return
	}
	key := healthKeyFor(model)
	r.mu.Lock()
	r.states[key] = healthy
	r.mu.Unlock()
}
