package routing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type healthyStub struct {
	name      string
	pingOK    bool
	invokeErr error
	invokes   int
}

func (m *healthyStub) Label() string { return m.name }

func (m *healthyStub) Startup(context.Context) error { return nil }

func (m *healthyStub) Ping(context.Context) (bool, error) { return m.pingOK, nil }

func (m *healthyStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *healthyStub) Invoke(*http.Request) (*http.Response, error) {
	m.invokes++
	if m.invokeErr != nil {
		return nil, m.invokeErr
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(m.name)),
	}, nil
}

type startupCountingStub struct {
	healthyStub
	pings atomic.Int32
}

func (m *startupCountingStub) Startup(context.Context) error { return nil }

func (m *startupCountingStub) Ping(context.Context) (bool, error) {
	m.pings.Add(1)
	return true, nil
}

func TestHealthyStartupStartsOneHealthCheckAcrossAliases(t *testing.T) {
	inner := &startupCountingStub{
		healthyStub: healthyStub{name: "local", pingOK: true},
	}
	model := Healthy(inner, time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	for _, alias := range []Model{model, Label("alias-a", model), Label("alias-b", model)} {
		if err := alias.Startup(ctx); err != nil {
			t.Fatal(err)
		}
	}

	deadline := time.Now().Add(100 * time.Millisecond)
	for inner.pings.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := inner.pings.Load(); got != 1 {
		t.Fatalf("health pings = %d, want 1", got)
	}
}

func startHealthy(t *testing.T, model Model) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	if err := model.Startup(ctx); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		healthy, err := model.Ping(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if healthy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("model did not become healthy")
}

func TestHealthyMarksUnhealthyAfterInvokeError(t *testing.T) {
	inner := &healthyStub{
		name:      "local",
		pingOK:    true,
		invokeErr: errors.New("connection refused"),
	}
	model := Healthy(inner, time.Hour)
	startHealthy(t, model)

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Invoke(req); err == nil {
		t.Fatal("expected invoke error")
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if healthy {
		t.Fatal("expected model to be marked unhealthy")
	}

	if _, err := model.Invoke(req); !errors.Is(err, ErrUnhealthy) {
		t.Fatalf("got %v, want %v", err, ErrUnhealthy)
	}
	if inner.invokes != 1 {
		t.Fatalf("inner invokes = %d, want 1", inner.invokes)
	}
}

func TestHealthyIgnoresCanceledInvoke(t *testing.T) {
	inner := &healthyStub{
		name:      "local",
		pingOK:    true,
		invokeErr: context.Canceled,
	}
	model := Healthy(inner, time.Hour)
	startHealthy(t, model)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Invoke(req); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want %v", err, context.Canceled)
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !healthy {
		t.Fatal("canceled invoke should not mark the model unhealthy")
	}
}

func TestHealthyIgnoresClientErrorStatus(t *testing.T) {
	inner := &healthyStub{
		name:   "local",
		pingOK: true,
		invokeErr: &UpstreamError{
			Upstream:   "ollama",
			Model:      "local",
			StatusCode: http.StatusBadRequest,
		},
	}
	model := Healthy(inner, time.Hour)
	startHealthy(t, model)

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Invoke(req); err == nil {
		t.Fatal("expected invoke error")
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !healthy {
		t.Fatal("client error should not mark the model unhealthy")
	}
}

func TestHealthyMarksUnhealthyAfterUpstreamFailure(t *testing.T) {
	inner := &healthyStub{
		name:   "local",
		pingOK: true,
		invokeErr: &UpstreamError{
			Upstream:   "ollama",
			Model:      "local",
			StatusCode: http.StatusBadGateway,
		},
	}
	model := Healthy(inner, time.Hour)
	startHealthy(t, model)

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Invoke(req); err == nil {
		t.Fatal("expected invoke error")
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if healthy {
		t.Fatal("expected upstream failure to mark the model unhealthy")
	}
}
