package routing

import (
	"sync"
	"sync/atomic"
)

// LimitSlot holds in-flight counts for one limit key.
type LimitSlot struct {
	max      atomic.Int32
	inFlight atomic.Int32
}

// Max returns the current concurrency capacity.
func (slot *LimitSlot) Max() int32 {
	if slot == nil {
		return 0
	}
	return slot.max.Load()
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

// Slot returns the shared slot for a limit identity and updates its capacity.
func (r *LimitRegistry) Slot(identity LimitIdentity, max int32) *LimitSlot {
	if r == nil {
		slot := &LimitSlot{}
		slot.max.Store(max)
		return slot
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	slot, ok := r.slots[identity]
	if !ok {
		slot = &LimitSlot{}
		r.slots[identity] = slot
	}
	slot.max.Store(max)
	return slot
}
