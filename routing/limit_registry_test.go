package routing

import "testing"

func TestLimitRegistrySharesSlotsAcrossWrappers(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}

	a := Limit(inner, 1, WithLimitRegistry(registry)).(*limitModel)
	b := Limit(inner, 1, WithLimitRegistry(registry)).(*limitModel)

	if a.slot != b.slot {
		t.Fatal("expected shared limit slot")
	}

	if !a.tryAcquire() {
		t.Fatal("expected first acquire")
	}
	if b.tryAcquire() {
		t.Fatal("expected second wrapper to be at capacity")
	}
	a.slot.inFlight.Add(-1)
	if !b.tryAcquire() {
		t.Fatal("expected acquire after release")
	}
}
