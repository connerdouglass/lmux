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

func TestClassifyFailoverUsesChosenUpstream(t *testing.T) {
	chosen := &upstreamNamedStub{label: "llama", upstream: "a", err: ErrUnhealthy}
	backup := &metricsStub{label: "backup"}

	classified := Classify(
		&classifyStub{name: "classifier", reply: classifierReply("a")},
		map[string]Model{"a": chosen},
		nil,
	)

	req := classifyRequest(t)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	failures := metrics.FailoversTotal.WithLabelValues(
		"demo", "a", metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(failures)

	_, err := Priority(classified, backup).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	if metrics.CollectorValue(failures) != before+1 {
		t.Fatalf("expected failover from_upstream=a when classify selects a[llama] and a is down")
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
