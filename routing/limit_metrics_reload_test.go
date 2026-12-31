package routing

import (
	"context"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

func TestLimitInflightGaugeNeverNegativeAfterSlotRelease(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}
	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})

	limited := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !limited.tryAcquire() {
		t.Fatal("acquire")
	}
	upstream, upModel := UpstreamLabels(inner)

	registry.SetActiveLimits(map[LimitIdentity]struct{}{})
	limited.releaseInflight(limited.slot)

	if v := metrics.LimitInflightValue("a", upstream, upModel); v < 0 {
		t.Fatalf("inflight = %v, must not be negative", v)
	}
}

func TestLimitInflightDroppedAfterDrainedSlotRemoved(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}
	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})

	limited := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !limited.tryAcquire() {
		t.Fatal("acquire")
	}

	upstream, upModel := UpstreamLabels(inner)

	registry.SetActiveLimits(map[LimitIdentity]struct{}{})
	limited.releaseInflight(limited.slot)

	if registry.SlotIfExists(id) != nil {
		t.Fatal("expected drained slot removed from registry")
	}
	if v := metrics.LimitInflightValue("a", upstream, upModel); v != 0 {
		t.Fatalf("inflight = %v, want 0 once slot is gone", v)
	}
}

func TestLimitReloadBackRestoresInflight(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}

	active := map[LimitIdentity]struct{}{id: {}}
	registry.SetActiveLimits(active)
	limited := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if err := limited.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}

	upstream, upModel := UpstreamLabels(inner)

	if !limited.tryAcquire() {
		t.Fatal("acquire")
	}
	if metrics.LimitInflightValue("a", upstream, upModel) != 1 {
		t.Fatalf("inflight want 1")
	}
}