package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

func TestPruneReloadMetricsDropsRemovedUpstream(t *testing.T) {
	metrics.RegisterMetrics()

	inner := &routingMetricsStub{name: "llama"}
	wrapped := routing.Healthy(inner, time.Hour)
	_ = wrapped.Startup(context.Background())

	metrics.ModelHealthy.WithLabelValues("llama", "llama").Set(1)
	metrics.ModelLoaded.WithLabelValues("llama", "llama").Set(1)
	metrics.LimitInflight.WithLabelValues("llama", "llama").Set(1)
	metrics.LimitCapacity.WithLabelValues("llama", "llama").Set(2)

	pruneReloadMetrics(map[string]routing.Model{"bot": wrapped}, nil)
	if metrics.CollectorValue(metrics.ModelHealthy.WithLabelValues("llama", "llama")) != 1 {
		t.Fatal("expected active healthy series to remain")
	}

	pruneReloadMetrics(map[string]routing.Model{"bot": routing.Priority(inner)}, nil)
	if metrics.CollectorValue(metrics.ModelHealthy.WithLabelValues("llama", "llama")) != 0 {
		t.Fatal("expected removed upstream healthy series to be pruned")
	}
	if metrics.CollectorValue(metrics.ModelLoaded.WithLabelValues("llama", "llama")) != 0 {
		t.Fatal("expected removed upstream loaded series to be pruned")
	}
	if metricsModelInflightCapacity("llama", "llama") {
		t.Fatal("expected removed limit gauges to be pruned")
	}
}

func TestPruneReloadMetricsWithoutHealthyClearsHealthySeries(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.ModelHealthy.WithLabelValues("llama", "llama").Set(1)

	inner := &routingMetricsStub{name: "llama"}
	pruneReloadMetrics(map[string]routing.Model{"plain": routing.Priority(inner)}, nil)

	if metrics.CollectorValue(metrics.ModelHealthy.WithLabelValues("llama", "llama")) != 0 {
		t.Fatal("expected no healthy series without healthy() wrapper")
	}
}

func metricsModelInflightCapacity(upstream, label string) bool {
	return metrics.CollectorValue(metrics.LimitInflight.WithLabelValues(upstream, label)) != 0 ||
		metrics.CollectorValue(metrics.LimitCapacity.WithLabelValues(upstream, label)) != 0
}

type routingMetricsStub struct {
	name string
}

func (m *routingMetricsStub) Label() string { return m.name }

func (m *routingMetricsStub) Startup(context.Context) error { return nil }

func (m *routingMetricsStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *routingMetricsStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *routingMetricsStub) Invoke(*http.Request) (*http.Response, error) {
	return nil, nil
}
