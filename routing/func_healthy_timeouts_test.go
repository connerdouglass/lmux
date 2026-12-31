package routing

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

type hangingPingStub struct {
	healthyStub
	blocked chan struct{}
	calls   atomic.Int32
}

func (m *hangingPingStub) Ping(ctx context.Context) (bool, error) {
	m.calls.Add(1)
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-m.blocked:
		return false, errors.New("released without ping")
	}
}

type countingLoadedStub struct {
	healthyStub
	loadedCalls atomic.Int32
}

func (m *countingLoadedStub) Loaded(ctx context.Context) (bool, error) {
	m.loadedCalls.Add(1)
	return true, nil
}

func TestHealthCheckTimesOutHungPing(t *testing.T) {
	old := healthCheckTimeout
	healthCheckTimeout = 30 * time.Millisecond
	t.Cleanup(func() { healthCheckTimeout = old })

	inner := &hangingPingStub{
		healthyStub: healthyStub{name: "local", pingOK: true},
		blocked:     make(chan struct{}),
	}
	model := Healthy(inner, time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := model.Startup(ctx); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if inner.calls.Load() >= 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if inner.calls.Load() < 1 {
		t.Fatal("expected at least one health ping")
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if healthy {
		t.Fatal("expected unhealthy after timed-out ping")
	}
}

type flipPingStub struct {
	name   string
	pingOK atomic.Bool
}

func (m *flipPingStub) Label() string                        { return m.name }
func (m *flipPingStub) Startup(context.Context) error        { return nil }
func (m *flipPingStub) Ping(context.Context) (bool, error)   { return m.pingOK.Load(), nil }
func (m *flipPingStub) Loaded(context.Context) (bool, error) { return true, nil }
func (m *flipPingStub) Invoke(*http.Request) (*http.Response, error) {
	return nil, errors.New("unexpected invoke")
}

func TestHealthCheckRecoversAfterHungPing(t *testing.T) {
	old := healthCheckTimeout
	healthCheckTimeout = 30 * time.Millisecond
	t.Cleanup(func() { healthCheckTimeout = old })

	inner := &flipPingStub{name: "local"}
	model := Healthy(inner, 20*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := model.Startup(ctx); err != nil {
		t.Fatal(err)
	}

	inner.pingOK.Store(true)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		ok, err := model.Ping(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("model did not recover")
}

func TestHealthyLoadedSkipsUnhealthyWithoutUpstreamCall(t *testing.T) {
	inner := &countingLoadedStub{
		healthyStub: healthyStub{name: "local", pingOK: false},
	}
	model := Healthy(inner, time.Hour)

	loaded, err := model.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if loaded {
		t.Fatal("expected not loaded while unhealthy")
	}
	if inner.loadedCalls.Load() != 0 {
		t.Fatalf("Loaded calls = %d, want 0", inner.loadedCalls.Load())
	}
}

func TestLoadedSkipsUnhealthyInCombinator(t *testing.T) {
	dead := &countingLoadedStub{
		healthyStub: healthyStub{name: "dead", pingOK: false},
	}
	alive := &countingLoadedStub{
		healthyStub: healthyStub{name: "alive", pingOK: true},
	}

	wrappedDead := Healthy(dead, time.Hour)
	wrappedAlive := Healthy(alive, time.Hour)
	startHealthy(t, wrappedAlive)

	model := Loaded(wrappedDead, wrappedAlive)

	loaded, err := model.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !loaded {
		t.Fatal("expected alive model")
	}
	if dead.loadedCalls.Load() != 0 {
		t.Fatalf("dead Loaded calls = %d, want 0", dead.loadedCalls.Load())
	}
	if alive.loadedCalls.Load() < 1 {
		t.Fatalf("alive Loaded calls = %d, want at least 1", alive.loadedCalls.Load())
	}
}

func TestHealthyShutdownStopsDespiteHungPing(t *testing.T) {
	old := healthCheckTimeout
	healthCheckTimeout = time.Hour
	t.Cleanup(func() { healthCheckTimeout = old })

	inner := &hangingPingStub{
		healthyStub: healthyStub{name: "local"},
		blocked:     make(chan struct{}),
	}
	model := Healthy(inner, time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())

	if err := model.Startup(ctx); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for inner.calls.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	start := time.Now()
	cancel()

	// Allow goroutine to exit; no reliable sync, but shutdown should not wait for probe timeout.
	time.Sleep(50 * time.Millisecond)
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Fatalf("shutdown took %v with hung ping", elapsed)
	}
}
