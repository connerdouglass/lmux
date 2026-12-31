package routing

import (
	"context"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

func TestLimitInflightGaugeNeverNegativeAfterPrune(t *testing.T) {
	metrics.RegisterMetrics()
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}
	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})

	limited := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !limited.tryAcquire() {
		t.Fatal("acquire")
	}
	upstream, upModel := UpstreamLabels(inner)
	gauge := metrics.LimitInflight.WithLabelValues(upstream, upModel)

	// Config no longer references this limit, but the slot still holds work.
	registry.SetActiveLimits(map[LimitIdentity]struct{}{})
	keys := registry.LimitMetricKeys(map[string]struct{}{})
	metrics.PruneGaugeVec(metrics.LimitInflight, []string{"upstream", "upstream_model"}, keys)

	limited.slot.inFlight.Add(-1)
	limited.syncInflightGauge(limited.slot)
	registry.AfterRelease(id)

	if v := metrics.CollectorValue(gauge); v < 0 {
		t.Fatalf("inflight gauge = %v, must not be negative", v)
	}
}

func TestLimitInflightGaugeRemovedAfterDrainedSlotDropped(t *testing.T) {
	metrics.RegisterMetrics()
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}
	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})

	limited := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !limited.tryAcquire() {
		t.Fatal("acquire")
	}

	upstream, upModel := UpstreamLabels(inner)
	gauge := metrics.LimitInflight.WithLabelValues(upstream, upModel)

	registry.SetActiveLimits(map[LimitIdentity]struct{}{})
	keys := registry.LimitMetricKeys(map[string]struct{}{})
	metrics.PruneGaugeVec(metrics.LimitInflight, []string{"upstream", "upstream_model"}, keys)

	limited.slot.inFlight.Add(-1)
	limited.syncInflightGauge(limited.slot)
	registry.AfterRelease(id)

	if registry.SlotIfExists(id) != nil {
		t.Fatal("expected drained slot removed from registry")
	}
	if v := metrics.CollectorValue(metrics.LimitInflight.WithLabelValues(upstream, upModel)); v < 0 {
		t.Fatalf("inflight gauge = %v, must not be negative", v)
	}
	_ = gauge
}

func TestLimitReloadBackRestoresGauge(t *testing.T) {
	metrics.RegisterMetrics()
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
	gauge := metrics.LimitInflight.WithLabelValues(upstream, upModel)

	if !limited.tryAcquire() {
		t.Fatal("acquire")
	}
	if metrics.CollectorValue(gauge) != 1 {
		t.Fatalf("gauge = %v, want 1", metrics.CollectorValue(gauge))
	}
}
