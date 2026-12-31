package routing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

type metricsStub struct {
	label string
	err   error
}

func (m *metricsStub) Label() string { return m.label }

func (m *metricsStub) Startup(context.Context) error { return nil }

func (m *metricsStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *metricsStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *metricsStub) Invoke(*http.Request) (*http.Response, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func (m *metricsStub) UpstreamMetricLabels() (string, string) {
	return "upstream-a", m.label
}

func TestSetModelHealthyGaugeUsesUpstreamLabel(t *testing.T) {
	model := &metricsStub{label: "llama"}
	gauge := metrics.ModelHealthy.WithLabelValues("upstream-a", "llama")
	before := metrics.CollectorValue(gauge)

	SetModelHealthyGauge(model, true)

	if metrics.CollectorValue(gauge) != before+1 {
		t.Fatalf("expected healthy gauge for upstream-a/llama")
	}
}

func TestRecordFailoverIncrementsCounter(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "gpt"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"gpt", "upstream-a", metrics.OutcomeError,
	)
	before := metrics.CollectorValue(counter)

	RecordFailover(req, &metricsStub{label: "model-a"}, errors.New("boom"))

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected failover increment")
	}
}

func TestRecordUpstreamAttemptUnavailable(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "gpt"))

	counter := metrics.UpstreamRequestsTotal.WithLabelValues(
		"gpt", "upstream-a", "model-a", metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	RecordUpstreamAttempt(req, &metricsStub{label: "model-a"}, ErrUnhealthy)

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected upstream unavailable increment")
	}
}

func TestPriorityFailoverOnCandidateError(t *testing.T) {
	first := &metricsStub{label: "first", err: errors.New("boom")}
	second := &metricsStub{label: "second"}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", "upstream-a", metrics.OutcomeError,
	)
	before := metrics.CollectorValue(counter)

	res, err := Priority(first, second).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected single failover increment")
	}
}
