package routing

import (
	"sync"
	"sync/atomic"
)

// LimitKey identifies a limit() slot shared across config generations.
type LimitKey struct {
	Upstream      string
	UpstreamModel string
	Max           int32
}

// LimitSlot holds in-flight counts for one limit key.
type LimitSlot struct {
	Max      int32
	inFlight atomic.Int32
}

// LimitRegistry carries limit() concurrency state across hot reloads.
type LimitRegistry struct {
	mu    sync.Mutex
	slots map[LimitKey]*LimitSlot
}

// NewLimitRegistry returns an empty limit registry.
func NewLimitRegistry() *LimitRegistry {
	return &LimitRegistry{
		slots: make(map[LimitKey]*LimitSlot),
	}
}

// Slot returns the shared slot for a candidate model and capacity.
func (r *LimitRegistry) Slot(model Model, max int32) *LimitSlot {
	if r == nil {
		return &LimitSlot{Max: max}
	}

	upstream, upstreamModel := UpstreamLabels(model)
	key := LimitKey{
		Upstream:      upstream,
		UpstreamModel: upstreamModel,
		Max:           max,
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	slot, ok := r.slots[key]
	if !ok {
		slot = &LimitSlot{Max: max}
		r.slots[key] = slot
	}
	return slot
}
