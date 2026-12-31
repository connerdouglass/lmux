package routing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/metrics"
)

var routingCombinatorMetricLabels = []string{
	"priority", "random", "race", "loaded", "healthy",
	"if", "override", "match", "classify", "label", "limit",
}

func assertNoCombinatorMetricLabel(t *testing.T, upstream, upstreamModel string) {
	t.Helper()
	for _, name := range routingCombinatorMetricLabels {
		if upstream == name || upstreamModel == name {
			t.Fatalf("metric label must not be combinator %q (got upstream=%q upstream_model=%q)",
				name, upstream, upstreamModel)
		}
	}
}

const (
	attributionUpstreamA = "gaming_a"
	attributionUpstreamB = "gaming_b"
)

func attributionFailA() Model {
	return &upstreamNamedStub{
		label:    "llama",
		upstream: attributionUpstreamA,
		err:      ErrUnhealthy,
	}
}

func attributionOKB() Model {
	return &upstreamNamedStub{
		label:    "llama",
		upstream: attributionUpstreamB,
	}
}

func TestUpstreamLabelsNeverUseCombinatorNames(t *testing.T) {
	t.Parallel()

	failA := attributionFailA()

	wrappers := []struct {
		name string
		wrap func(Model) Model
	}{
		{name: "label", wrap: func(m Model) Model { return Label("gaming_a", m) }},
		{name: "limit", wrap: func(m Model) Model { return Limit(m, 1) }},
		{name: "healthy", wrap: func(m Model) Model {
			return Healthy(m, time.Hour)
		}},
		{name: "loaded", wrap: func(m Model) Model { return Loaded(m) }},
		{name: "override", wrap: func(m Model) Model { return Override(m, nil) }},
	}

	for _, tc := range wrappers {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wrapped := tc.wrap(failA)
			upstream, upstreamModel := UpstreamLabels(wrapped)
			assertNoCombinatorMetricLabel(t, upstream, upstreamModel)
			if upstream != attributionUpstreamA || upstreamModel != "llama" {
				t.Fatalf("UpstreamLabels(%s) = (%q, %q), want (%q, llama)",
					tc.name, upstream, upstreamModel, attributionUpstreamA)
			}
		})
	}

	t.Run("nested_loaded_healthy_limit", func(t *testing.T) {
		wrapped := Loaded(Healthy(Limit(Label("gaming_a", failA), 1), time.Hour))
		upstream, upstreamModel := UpstreamLabels(wrapped)
		assertNoCombinatorMetricLabel(t, upstream, upstreamModel)
		if upstream != attributionUpstreamA || upstreamModel != "llama" {
			t.Fatalf("nested UpstreamLabels = (%q, %q)", upstream, upstreamModel)
		}
	})

	t.Run("multi_loaded_combinator_label", func(t *testing.T) {
		upstream, upstreamModel := UpstreamLabels(Loaded(attributionFailA(), attributionOKB()))
		assertNoCombinatorMetricLabel(t, upstream, upstreamModel)
		if upstream != MetricsNoUpstream {
			t.Fatalf("multi-child loaded without peel = %q, want %q", upstream, MetricsNoUpstream)
		}
		_ = upstreamModel
	})

	// if and match are compile-time routing; they expand to trees of the runtime builtins above.
}

func TestPriorityFailoverUsesFirstUpstream(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	res, err := Priority(
		Label("gaming_a", attributionFailA()),
		attributionOKB(),
	).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected failover from %q via priority", attributionUpstreamA)
	}
}

func TestMetricCountersUseRealUpstreamNames(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	t.Run("failover_label", func(t *testing.T) {
		counter := metrics.FailoversTotal.WithLabelValues(
			"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
		)
		before := metrics.CollectorValue(counter)
		RecordFailover(req, Label("gaming_a", attributionFailA()), ErrUnhealthy)
		if metrics.CollectorValue(counter) != before+1 {
			t.Fatal("expected failover from gaming_a")
		}
	})

	t.Run("failover_loaded", func(t *testing.T) {
		counter := metrics.FailoversTotal.WithLabelValues(
			"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
		)
		before := metrics.CollectorValue(counter)
		RecordFailover(req, Loaded(Healthy(attributionFailA(), time.Hour)), ErrUnhealthy)
		if metrics.CollectorValue(counter) != before+1 {
			t.Fatal("expected failover from gaming_a through loaded")
		}
	})

	t.Run("upstream_attempt_healthy", func(t *testing.T) {
		counter := metrics.UpstreamRequestsTotal.WithLabelValues(
			"demo", attributionUpstreamA, "llama", metrics.OutcomeUnavailable,
		)
		before := metrics.CollectorValue(counter)
		RecordUpstreamAttempt(req, Healthy(attributionFailA(), time.Hour), ErrUnhealthy)
		if metrics.CollectorValue(counter) != before+1 {
			t.Fatal("expected upstream attempt attributed to gaming_a")
		}
	})

	t.Run("limit_rejection", func(t *testing.T) {
		counter := metrics.LimitRejectionsTotal.WithLabelValues(
			"demo", attributionUpstreamA, "llama",
		)
		before := metrics.CollectorValue(counter)
		RecordLimitRejection(req, Limit(attributionFailA(), 1))
		if metrics.CollectorValue(counter) != before+1 {
			t.Fatal("expected limit rejection on gaming_a")
		}
	})
}

func TestPriorityFailoverThroughEachWrapper(t *testing.T) {
	wrappers := []struct {
		name string
		wrap func(Model) Model
	}{
		{name: "label", wrap: func(m Model) Model { return Label("gaming_a", m) }},
		{name: "limit", wrap: func(m Model) Model { return Limit(m, 1) }},
		{name: "healthy", wrap: func(m Model) Model {
			return Healthy(m, time.Hour)
		}},
		{name: "loaded", wrap: func(m Model) Model { return Loaded(m) }},
		{name: "override", wrap: func(m Model) Model { return Override(m, nil) }},
	}

	for _, tc := range wrappers {
		t.Run(tc.name, func(t *testing.T) {
			first := tc.wrap(attributionFailA())
			second := attributionOKB()

			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

			counter := metrics.FailoversTotal.WithLabelValues(
				"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
			)
			before := metrics.CollectorValue(counter)

			res, err := Priority(first, second).Invoke(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()

			if metrics.CollectorValue(counter) != before+1 {
				t.Fatalf("expected failover from %q through %s wrapper", attributionUpstreamA, tc.name)
			}
		})
	}
}

func TestProbeGaugesUseRealUpstreamNames(t *testing.T) {
	failA := attributionFailA()

	t.Run("healthy", func(t *testing.T) {
		gauge := metrics.ModelHealthy.WithLabelValues(attributionUpstreamA, "llama")
		SetModelHealthyGauge(Healthy(failA, time.Hour), true)
		if metrics.CollectorValue(gauge) != 1 {
			t.Fatal("expected healthy gauge for gaming_a/llama")
		}
	})

	t.Run("loaded", func(t *testing.T) {
		gauge := metrics.ModelLoaded.WithLabelValues(attributionUpstreamA, "llama")
		SetModelLoadedGauge(Loaded(failA), true)
		if metrics.CollectorValue(gauge) != 1 {
			t.Fatal("expected loaded gauge for gaming_a/llama")
		}
	})
}

func TestClassifyFailedCandidatePreservesUpstream(t *testing.T) {
	chosen := Loaded(Label("gaming_a", attributionFailA()))
	classified := Classify(
		&classifyStub{name: "classifier", reply: classifierReply("a")},
		map[string]Model{"a": chosen},
		attributionOKB(),
	)

	req := classifyRequest(t)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	_, err := Priority(classified, &upstreamNamedStub{label: "backup", upstream: "backup"}).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected classify failure attributed to %q", attributionUpstreamA)
	}
}

type loadedInvokeStub struct {
	upstream  string
	label     string
	loaded    bool
	invokeErr error
}

func (s *loadedInvokeStub) Label() string { return s.label }

func (s *loadedInvokeStub) Startup(context.Context) error { return nil }

func (s *loadedInvokeStub) Ping(context.Context) (bool, error) { return true, nil }

func (s *loadedInvokeStub) Loaded(context.Context) (bool, error) { return s.loaded, nil }

func (s *loadedInvokeStub) Invoke(*http.Request) (*http.Response, error) {
	if s.invokeErr != nil {
		return nil, s.invokeErr
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func (s *loadedInvokeStub) UpstreamMetricLabels() (string, string) {
	return s.upstream, s.label
}

func TestPriorityFailoverThroughMultiChildLoaded(t *testing.T) {
	a := &loadedInvokeStub{
		upstream:  attributionUpstreamA,
		label:     "llama",
		loaded:    true,
		invokeErr: ErrUnhealthy,
	}
	b := &loadedInvokeStub{
		upstream: attributionUpstreamB,
		label:    "llama",
		loaded:   true,
	}
	backup := attributionOKB()

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	res, err := Priority(Loaded(a, b), backup).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatal("expected failover from gaming_a when loaded picks a and invoke fails")
	}
}

func TestPriorityFailoverThroughMultiChildRandom(t *testing.T) {
	a := &loadedInvokeStub{
		upstream:  attributionUpstreamA,
		label:     "llama",
		loaded:    true,
		invokeErr: ErrUnhealthy,
	}
	b := &loadedInvokeStub{
		upstream:  attributionUpstreamB,
		label:     "llama",
		loaded:    true,
		invokeErr: ErrUnhealthy,
	}
	backup := attributionOKB()

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counterA := metrics.FailoversTotal.WithLabelValues(
		"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
	)
	counterB := metrics.FailoversTotal.WithLabelValues(
		"demo", attributionUpstreamB, metrics.OutcomeUnavailable,
	)
	beforeA := metrics.CollectorValue(counterA)
	beforeB := metrics.CollectorValue(counterB)

	res, err := Priority(Random(a, b), backup).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	gotA := metrics.CollectorValue(counterA) - beforeA
	gotB := metrics.CollectorValue(counterB) - beforeB
	if gotA+gotB < 1 {
		t.Fatal("expected random multi-child failure to emit at least one upstream failover")
	}
	assertNoCombinatorMetricLabel(t, attributionUpstreamA, "llama")
}

func TestPriorityFailoverThroughMultiChildRace(t *testing.T) {
	a := &loadedInvokeStub{
		upstream:  attributionUpstreamA,
		label:     "llama",
		loaded:    true,
		invokeErr: ErrUnhealthy,
	}
	backup := attributionOKB()

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", attributionUpstreamA, metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	res, err := Priority(Race(a), backup).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatal("expected failover from gaming_a when race candidate invoke fails")
	}
}

func TestLoadedNoCandidateFailoverUsesNone(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.FailoversTotal.WithLabelValues(
		"demo", MetricsNoUpstream, metrics.OutcomeUnavailable,
	)
	before := metrics.CollectorValue(counter)

	res, err := Priority(
		Loaded(
			&loadedInvokeStub{upstream: attributionUpstreamA, label: "llama", loaded: false},
			&loadedInvokeStub{upstream: attributionUpstreamB, label: "llama", loaded: false},
		),
		attributionOKB(),
	).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatal("expected failover from _none when loaded() finds no candidate")
	}
}

func TestWrapFailedCandidatePreservesErrorsIs(t *testing.T) {
	wrapped := wrapFailedCandidate(MetricsNoUpstreamModel, ErrNotLoaded)
	if !errors.Is(wrapped, ErrNotLoaded) {
		t.Fatalf("expected errors.Is(ErrNotLoaded), got %v", wrapped)
	}
}
