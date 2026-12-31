package routing

import (
	"sync"
	"sync/atomic"
)

// LimitSlot holds in-flight counts for one limit key.
type LimitSlot struct {
	Max      int32
	inFlight atomic.Int32
}

// LimitRegistry carries limit() concurrency state across hot reloads.
type LimitRegistry struct {
	mu    sync.Mutex
	slots map[LimitIdentity]*LimitSlot
}

// NewLimitRegistry returns an empty limit registry.
func NewLimitRegistry() *LimitRegistry {
	return &LimitRegistry{
		slots: make(map[LimitIdentity]*LimitSlot),
	}
}

// Slot returns the shared slot for a limit identity.
func (r *LimitRegistry) Slot(identity LimitIdentity) *LimitSlot {
	if r == nil {
		return &LimitSlot{Max: identity.Max}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	slot, ok := r.slots[identity]
	if !ok {
		slot = &LimitSlot{Max: identity.Max}
		r.slots[identity] = slot
		return slot
	}
	if slot.Max != identity.Max {
		slot = &LimitSlot{Max: identity.Max}
		r.slots[identity] = slot
	}
	return slot
}
