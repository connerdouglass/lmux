package routing

import "testing"

func TestLimitRegistrySharesSlotsForSameIdentity(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}

	identity := LimitIdentity{
		PublicModel:   "one",
		Path:          "0",
		Upstream:      "u",
		UpstreamModel: "local",
		Max:           1,
	}

	a := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(identity)).(*limitModel)
	b := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(identity)).(*limitModel)

	if a.slot != b.slot {
		t.Fatal("expected shared limit slot for same identity")
	}
}

func TestLimitRegistrySeparatesDistinctExpressions(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}

	one := Limit(inner, 1,
		WithLimitRegistry(registry),
		WithLimitIdentity(LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local", Max: 1}),
	).(*limitModel)
	two := Limit(inner, 1,
		WithLimitRegistry(registry),
		WithLimitIdentity(LimitIdentity{PublicModel: "b", Path: "0", Upstream: "u", UpstreamModel: "local", Max: 1}),
	).(*limitModel)

	if one.slot == two.slot {
		t.Fatal("expected separate slots for different public models")
	}

	if !one.tryAcquire() {
		t.Fatal("expected first acquire")
	}
	if !two.tryAcquire() {
		t.Fatal("expected independent second limit expression")
	}
}

func TestLimitRegistryMaxChangeUsesFreshCapacity(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local", Max: 1}

	first := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !first.tryAcquire() {
		t.Fatal("acquire")
	}

	id.Max = 2
	second := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if second.slot.Max != 2 {
		t.Fatalf("max = %d, want 2", second.slot.Max)
	}
	if !second.tryAcquire() {
		t.Fatal("expected new max to allow another slot")
	}
}
