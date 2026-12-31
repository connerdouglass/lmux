package routing

import (
	"context"
	"net/http"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

func TestLimitMetricsSeparatePublicModelsSameUpstream(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	inner := &limitMetricsStub{name: "mock"}
	lmOne := Limit(inner, 1).(*limitModel)
	lmTwo := Limit(inner, 1).(*limitModel)
	lmOne.registerMetricSource("one", true)
	lmTwo.registerMetricSource("two", true)
	t.Cleanup(func() {
		metrics.LimitSources.Unregister(lmOne.metricSource)
		metrics.LimitSources.Unregister(lmTwo.metricSource)
	})

	lmOne.inFlight.Add(1)

	if got := metrics.LimitInflightValue("one", "mock", "mock"); got != 1 {
		t.Fatalf("one inflight = %v, want 1", got)
	}
	if got := metrics.LimitInflightValue("two", "mock", "mock"); got != 0 {
		t.Fatalf("two inflight = %v, want 0 while one holds", got)
	}

	lmTwo.inFlight.Add(1)
	if got := metrics.LimitInflightValue("two", "mock", "mock"); got != 1 {
		t.Fatalf("two inflight = %v, want 1", got)
	}

	lmOne.releaseInflightSlot()
	lmTwo.releaseInflightSlot()

	if got := metrics.LimitInflightValue("one", "mock", "mock"); got < 0 {
		t.Fatalf("one inflight negative: %v", got)
	}
	if got := metrics.LimitInflightValue("two", "mock", "mock"); got < 0 {
		t.Fatalf("two inflight negative: %v", got)
	}
}

func TestLimitMetricsSumMultipleLimitsSameModel(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	inner := &limitMetricsStub{name: "mock"}
	wrapped := Priority(Limit(inner, 1), Limit(inner, 2))
	RegisterLimitSources(map[string]Model{"assistant": wrapped})
	t.Cleanup(func() {
		UnregisterLimitSources(map[string]Model{"assistant": wrapped})
	})

	if got := metrics.LimitCapacityValue("assistant", "mock", "mock"); got != 3 {
		t.Fatalf("capacity sum = %v, want 3", got)
	}
}

func TestLimitMetricsIncludesDrainingGeneration(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	inner := &limitMetricsStub{name: "mock"}
	oldLimit := Limit(inner, 1).(*limitModel)
	newLimit := Limit(inner, 2).(*limitModel)

	publicOld := map[string]Model{"assistant": oldLimit}
	publicNew := map[string]Model{"assistant": newLimit}

	RegisterLimitSources(publicOld)
	RegisterLimitSources(publicNew)
	SetLimitSourcesActive(publicOld, false)

	oldLimit.inFlight.Add(1)

	if got := metrics.LimitInflightValue("assistant", "mock", "mock"); got != 1 {
		t.Fatalf("inflight while draining = %v, want 1", got)
	}
	if got := metrics.LimitCapacityValue("assistant", "mock", "mock"); got != 2 {
		t.Fatalf("capacity from active gen = %v, want 2", got)
	}

	oldLimit.inFlight.Add(-1)
	metrics.LimitSources.Unregister(oldLimit.metricSource)
	oldLimit.metricSource = nil

	if got := metrics.LimitInflightValue("assistant", "mock", "mock"); got != 0 {
		t.Fatalf("inflight after old gen drained = %v, want 0", got)
	}
}

type limitMetricsStub struct {
	name string
}

func (m *limitMetricsStub) Label() string { return m.name }

func (m *limitMetricsStub) Startup(context.Context) error { return nil }

func (m *limitMetricsStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *limitMetricsStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *limitMetricsStub) Invoke(*http.Request) (*http.Response, error) { return nil, nil }
