package routing

import (
	"context"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

func TestLimitStartupDoesNotResetInflightGauge(t *testing.T) {
	metrics.RegisterMetrics()
	registry := NewLimitRegistry()
	inner := &healthyStub{name: "local", pingOK: true}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "local"}

	first := Limit(inner, 1, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if !first.tryAcquire() {
		t.Fatal("acquire")
	}

	second := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if err := second.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}

	upstream, upModel := UpstreamLabels(inner)
	gauge := metrics.LimitInflight.WithLabelValues(upstream, upModel)
	if v := metrics.CollectorValue(gauge); v < 0 {
		t.Fatalf("inflight gauge = %v, must not be negative", v)
	}
	if v := metrics.CollectorValue(gauge); v != 1 {
		t.Fatalf("inflight gauge = %v, want 1", v)
	}
}
