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
	"github.com/prometheus/client_golang/prometheus/testutil"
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

func TestRecordFailoverIncrementsCounter(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "gpt"))

	counter := metrics.FailoversTotal.WithLabelValues("gpt", "upstream-a")
	before := testutil.ToFloat64(counter)

	RecordFailover(req, &metricsStub{label: "model-a"})

	after := testutil.ToFloat64(counter)
	if after != before+1 {
		t.Fatalf("counter went from %v to %v", before, after)
	}
}

func TestRecordUpstreamAttemptUnavailable(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "gpt"))

	counter := metrics.UpstreamRequestsTotal.WithLabelValues(
		"gpt", "upstream-a", "model-a", metrics.OutcomeUnavailable,
	)
	before := testutil.ToFloat64(counter)

	RecordUpstreamAttempt(req, &metricsStub{label: "model-a"}, ErrUnhealthy)

	if testutil.ToFloat64(counter) != before+1 {
		t.Fatalf("expected upstream unavailable increment")
	}
}

func TestPriorityFailoverOnCandidateError(t *testing.T) {
	first := &metricsStub{label: "first", err: errors.New("boom")}
	second := &metricsStub{label: "second"}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues("demo", "upstream-a")
	before := testutil.ToFloat64(counter)

	res, err := Priority(first, second).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if testutil.ToFloat64(counter) != before+1 {
		t.Fatalf("expected single failover increment")
	}
}
