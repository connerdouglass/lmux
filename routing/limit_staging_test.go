package routing

import "testing"

func TestDiscardStagingLeavesLiveCapacity(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}

	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})

	wrapper := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !wrapper.tryAcquire() {
		t.Fatal("acquire")
	}

	registry.BeginStaging()
	_ = Limit(inner, 5, WithLimitRegistry(registry), WithLimitIdentity(id))
	registry.DiscardStaging()

	if wrapper.ensureSlot().Max() != 1 {
		t.Fatalf("max = %d, want 1 after discarded staging", wrapper.ensureSlot().Max())
	}
	if wrapper.tryAcquire() {
		t.Fatal("expected second acquire to stay blocked at capacity 1")
	}
}
