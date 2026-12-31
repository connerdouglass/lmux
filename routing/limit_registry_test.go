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
		WithLimitIdentity(LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}),
	).(*limitModel)
	two := Limit(inner, 1,
		WithLimitRegistry(registry),
		WithLimitIdentity(LimitIdentity{PublicModel: "b", Path: "0", Upstream: "u", UpstreamModel: "local"}),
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

func TestLimitRegistryMaxIncreaseRespectsInFlight(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}

	first := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !first.tryAcquire() {
		t.Fatal("acquire")
	}

	second := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if first.slot != second.slot {
		t.Fatal("expected same slot after max increase")
	}
	if second.slot.Max() != 2 {
		t.Fatalf("max = %d, want 2", second.slot.Max())
	}
	if !second.tryAcquire() {
		t.Fatal("expected one additional slot after max 1 -> 2 with one held")
	}
	if second.tryAcquire() {
		t.Fatal("expected third acquire to fail at capacity 2")
	}
}

func TestLimitRegistryMaxDecreaseBlocksUntilDrain(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}

	wrapper := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !wrapper.tryAcquire() {
		t.Fatal("acquire one")
	}
	if !wrapper.tryAcquire() {
		t.Fatal("acquire two")
	}

	reduced := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if reduced.slot.Max() != 1 {
		t.Fatalf("max = %d, want 1", reduced.slot.Max())
	}
	if reduced.tryAcquire() {
		t.Fatal("expected acquire blocked while in-flight exceeds new max")
	}

	wrapper.slot.inFlight.Add(-1)
	if reduced.tryAcquire() {
		t.Fatal("expected acquire blocked with in-flight still at new max")
	}

	wrapper.slot.inFlight.Add(-1)
	if !reduced.tryAcquire() {
		t.Fatal("expected acquire after in-flight dropped below new max")
	}
}
