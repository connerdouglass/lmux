package routing

import (
	"context"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

func TestLimitStartupDoesNotResetInflightGauge(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}
	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})

	first := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !first.tryAcquire() {
		t.Fatal("acquire")
	}

	second := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if err := second.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}

	if v := metrics.LimitInflightValue(id.PublicModel, id.Upstream, id.UpstreamModel); v < 0 {
		t.Fatalf("inflight = %v, must not be negative", v)
	}
	if v := metrics.LimitInflightValue(id.PublicModel, id.Upstream, id.UpstreamModel); v != 1 {
		t.Fatalf("inflight = %v, want 1", v)
	}
}
