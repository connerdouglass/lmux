package routing

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

type upstreamNamedStub struct {
	label    string
	upstream string
	err      error
}

func (m *upstreamNamedStub) Label() string { return m.label }

func (m *upstreamNamedStub) Startup(context.Context) error { return nil }

func (m *upstreamNamedStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *upstreamNamedStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *upstreamNamedStub) Invoke(*http.Request) (*http.Response, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func (m *upstreamNamedStub) UpstreamMetricLabels() (string, string) {
	return m.upstream, m.label
}

func TestUpstreamLabelsThroughOverride(t *testing.T) {
	inner := &upstreamNamedStub{label: "llama", upstream: "a"}
	wrapped := Override(inner, nil)

	upstream, model := UpstreamLabels(wrapped)
	if upstream != "a" || model != "llama" {
		t.Fatalf("got (%q, %q), want (a, llama)", upstream, model)
	}
}

func TestUpstreamLabelsThroughClassify(t *testing.T) {
	target := &upstreamNamedStub{label: "llama", upstream: "b"}
	cm := Classify(
		&upstreamNamedStub{label: "classifier", upstream: "cls"},
		map[string]Model{"x": target},
		nil,
	)

	upstream, model := UpstreamLabels(cm)
	if upstream != "cls" || model != "classifier" {
		t.Fatalf("classify without fallback: got (%q, %q), want (cls, classifier)", upstream, model)
	}

	withFallback := Classify(
		&upstreamNamedStub{label: "classifier", upstream: "cls"},
		map[string]Model{"x": target},
		target,
	)
	upstream, model = UpstreamLabels(withFallback)
	if upstream != "b" || model != "llama" {
		t.Fatalf("classify with fallback: got (%q, %q), want (b, llama)", upstream, model)
	}
}

func TestPriorityFailoverUsesUpstreamNameThroughOverride(t *testing.T) {
	first := Override(
		&upstreamNamedStub{label: "llama", upstream: "gaming_a", err: ErrUnhealthy},
		nil,
	)
	second := &metricsStub{label: "backup"}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", "gaming_a", metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	res, err := Priority(first, second).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected failover with from_upstream=gaming_a")
	}
}

func TestPriorityDoesNotFailoverOnLastCandidate(t *testing.T) {
	only := &metricsStub{label: "solo", err: ErrUnhealthy}
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", "upstream-a", metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	_, _ = Priority(only).Invoke(req)

	if metrics.CollectorValue(counter) != before {
		t.Fatalf("expected no failover when the last candidate fails")
	}
}
