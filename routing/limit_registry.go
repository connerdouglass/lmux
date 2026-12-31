package routing

import (
	"sync"
	"sync/atomic"

	"github.com/connerdouglass/lmux/metrics"
)

// LimitSlot holds in-flight counts for one limit key.
type LimitSlot struct {
	max      atomic.Int32
	inFlight atomic.Int32

	metricSource *metrics.LimitSource
}

// Max returns the current concurrency capacity.
func (slot *LimitSlot) Max() int32 {
	if slot == nil {
		return 0
	}
	return slot.max.Load()
}

// InFlightCount returns active acquisitions.
func (slot *LimitSlot) InFlightCount() int32 {
	if slot == nil {
		return 0
	}
	return slot.inFlight.Load()
}

func notifyLimitSlot(slot *LimitSlot) {
	if slot != nil && slot.metricSource != nil {
		metrics.LimitSources.NotifySource(slot.metricSource)
	}
}

// LimitRegistry carries limit() concurrency state across hot reloads.
type LimitRegistry struct {
	mu      sync.Mutex
	slots   map[LimitIdentity]*LimitSlot
	active  map[LimitIdentity]struct{}
	pending map[LimitIdentity]int32
	staging bool
}

// NewLimitRegistry returns an empty limit registry.
func NewLimitRegistry() *LimitRegistry {
	return &LimitRegistry{
		slots: make(map[LimitIdentity]*LimitSlot),
	}
}

// BeginStaging defers capacity changes until CommitStaging.
func (r *LimitRegistry) BeginStaging() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending == nil {
		r.pending = make(map[LimitIdentity]int32)
	}
	for k := range r.pending {
		delete(r.pending, k)
	}
	r.staging = true
}

// DiscardStaging drops staged capacities without touching live slots.
func (r *LimitRegistry) DiscardStaging() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for k := range r.pending {
		delete(r.pending, k)
	}
	r.staging = false
}

// SetActiveLimits records limit expressions referenced by the live routing graph.
func (r *LimitRegistry) SetActiveLimits(active map[LimitIdentity]struct{}) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.active = active
	r.syncMetricSourcesActiveLocked()
}

// CommitStaging applies staged capacities for limit expressions in the active graph.
func (r *LimitRegistry) CommitStaging(active map[LimitIdentity]struct{}) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, max := range r.pending {
		if _, ok := active[id]; ok {
			slot := r.slotLocked(id)
			slot.max.Store(max)
		}
	}
	for k := range r.pending {
		delete(r.pending, k)
	}
	r.staging = false
	r.active = active
	r.syncMetricSourcesActiveLocked()
}

// StageCapacity records a desired capacity during compilation.
func (r *LimitRegistry) StageCapacity(identity LimitIdentity, max int32) *LimitSlot {
	if r == nil {
		slot := &LimitSlot{}
		slot.max.Store(max)
		return slot
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.staging {
		r.pending[identity] = max
		return r.slots[identity]
	}
	slot := r.slotLocked(identity)
	slot.max.Store(max)
	return slot
}

// SlotIfExists returns a slot without creating one (tests and diagnostics).
func (r *LimitRegistry) SlotIfExists(identity LimitIdentity) *LimitSlot {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.slots[identity]
}

// Slot returns the shared slot for a limit identity, creating it when not staging.
func (r *LimitRegistry) Slot(identity LimitIdentity) *LimitSlot {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.slotLocked(identity)
}

func (r *LimitRegistry) slotLocked(identity LimitIdentity) *LimitSlot {
	slot, ok := r.slots[identity]
	if !ok {
		slot = &LimitSlot{}
		r.slots[identity] = slot
		r.attachMetricSourceLocked(identity, slot)
	}
	return slot
}

func (r *LimitRegistry) attachMetricSourceLocked(identity LimitIdentity, slot *LimitSlot) {
	if slot.metricSource != nil {
		return
	}
	active := false
	if _, ok := r.active[identity]; ok {
		active = true
	}
	src := &metrics.LimitSource{
		PublicModel:   identity.PublicModel,
		Upstream:      identity.Upstream,
		UpstreamModel: identity.UpstreamModel,
		InFlight:      &slot.inFlight,
		MaxAtomic:     &slot.max,
	}
	src.SetActive(active)
	slot.metricSource = src
	metrics.LimitSources.Register(src)
}

func (r *LimitRegistry) syncMetricSourcesActiveLocked() {
	for id, slot := range r.slots {
		if slot.metricSource == nil {
			continue
		}
		_, live := r.active[id]
		slot.metricSource.SetActive(live)
	}
}

// AfterRelease drops drained slots that are no longer referenced by the active graph.
func (r *LimitRegistry) AfterRelease(identity LimitIdentity) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	slot := r.slots[identity]
	if slot == nil || slot.inFlight.Load() > 0 {
		return
	}
	if _, live := r.active[identity]; live {
		return
	}

	if slot.metricSource != nil {
		metrics.LimitSources.Unregister(slot.metricSource)
		slot.metricSource = nil
	}
	delete(r.slots, identity)
}
