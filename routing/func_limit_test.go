package routing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type slotStub struct {
	label string

	mu        sync.Mutex
	inFlight  int
	maxSeen   int
	invokeErr error
	status    int
	body      string
	streaming bool
	readDelay time.Duration
	onInvoke  func()

	panicOnInvoke bool
}

func (m *slotStub) Label() string { return m.label }

func (m *slotStub) Startup(context.Context) error { return nil }

func (m *slotStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *slotStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *slotStub) Invoke(req *http.Request) (*http.Response, error) {
	if m.panicOnInvoke {
		panic("invoke panic")
	}

	if m.onInvoke != nil {
		m.onInvoke()
	}

	m.mu.Lock()
	m.inFlight++
	if m.inFlight > m.maxSeen {
		m.maxSeen = m.inFlight
	}
	m.mu.Unlock()

	if m.invokeErr != nil {
		m.mu.Lock()
		m.inFlight--
		m.mu.Unlock()
		return nil, m.invokeErr
	}

	status := m.status
	if status == 0 {
		status = http.StatusOK
	}

	body := m.body
	if body == "" {
		body = m.label
	}

	headers := make(http.Header)
	contentType := "application/json"
	if m.streaming {
		contentType = "text/event-stream"
	}
	headers.Set("Content-Type", contentType)

	tracked := &slotTrackedBody{
		parent: m,
		ctx:    req.Context(),
		data:   []byte(body),
		delay:  m.readDelay,
	}

	return &http.Response{
		StatusCode: status,
		Header:     headers,
		Body:       tracked,
	}, nil
}

type slotTrackedBody struct {
	parent *slotStub
	ctx    context.Context
	data   []byte
	delay  time.Duration
	offset int
	closed atomic.Bool
}

func (b *slotTrackedBody) Read(p []byte) (int, error) {
	if b.delay > 0 && b.offset == 0 {
		timer := time.NewTimer(b.delay)
		defer timer.Stop()
		select {
		case <-b.ctx.Done():
			return 0, b.ctx.Err()
		case <-timer.C:
		}
	}

	if b.offset >= len(b.data) {
		return 0, io.EOF
	}

	n := copy(p, b.data[b.offset:])
	b.offset += n
	return n, nil
}

func (b *slotTrackedBody) Close() error {
	if !b.closed.CompareAndSwap(false, true) {
		return nil
	}

	b.parent.mu.Lock()
	b.parent.inFlight--
	b.parent.mu.Unlock()
	return nil
}

func asLimitModel(t *testing.T, model Model) *limitModel {
	t.Helper()
	limited, ok := model.(*limitModel)
	if !ok {
		t.Fatalf("expected *limitModel, got %T", model)
	}
	return limited
}

func TestLimitRejectsOverCapacity(t *testing.T) {
	inner := &slotStub{label: "inner"}
	limited := Limit(inner, 2)
	asLimit := asLimitModel(t, limited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	var bodies []io.ReadCloser
	for range 2 {
		res, err := limited.Invoke(req)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, res.Body)
	}

	if asLimit.InFlight() != 2 {
		t.Fatalf("in flight = %d, want 2", asLimit.InFlight())
	}

	if _, err := limited.Invoke(req); !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("got %v, want ErrConcurrencyLimit", err)
	}

	for _, body := range bodies {
		_ = body.Close()
	}

	if asLimit.InFlight() != 0 {
		t.Fatalf("in flight = %d, want 0 after close", asLimit.InFlight())
	}
}

func TestLimitAboveInt32DoesNotWrap(t *testing.T) {
	inner := &slotStub{label: "inner"}
	limited := Limit(inner, 1<<32)
	asLimit := asLimitModel(t, limited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := limited.Invoke(req)
	if err != nil {
		t.Fatalf("got %v, want successful invoke for limit 4294967296", err)
	}
	_ = res.Body.Close()

	if asLimit.InFlight() != 0 {
		t.Fatalf("in flight = %d, want 0 after close", asLimit.InFlight())
	}
}

func TestLimitPriorityFallback(t *testing.T) {
	inner := &slotStub{label: "gpu"}
	fallback := &slotStub{label: "fallback"}
	limited := Limit(inner, 1)
	model := Priority(limited, fallback)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	first, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	second, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	if got := readBody(t, second); got != "fallback" {
		t.Fatalf("second response = %q, want fallback", got)
	}

	_ = first.Body.Close()

	third, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := readBody(t, third); got != "gpu" {
		t.Fatalf("third response = %q, want gpu", got)
	}
	_ = third.Body.Close()
}

func TestLimitReleasesOnInvokeError(t *testing.T) {
	inner := &slotStub{
		label:     "inner",
		invokeErr: errors.New("upstream down"),
	}
	limited := Limit(inner, 1)
	asLimit := asLimitModel(t, limited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := limited.Invoke(req); err == nil {
		t.Fatal("expected error")
	}

	if asLimit.InFlight() != 0 {
		t.Fatalf("in flight = %d, want 0", asLimit.InFlight())
	}
}

func TestLimitReleasesOnNonSuccessStatus(t *testing.T) {
	inner := &slotStub{
		label:  "inner",
		status: http.StatusBadGateway,
	}
	limited := Limit(inner, 1)
	asLimit := asLimitModel(t, limited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := limited.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d", res.StatusCode)
	}
	_ = res.Body.Close()

	if asLimit.InFlight() != 0 {
		t.Fatalf("in flight = %d, want 0", asLimit.InFlight())
	}
}

func TestLimitReleasesOnClientDisconnect(t *testing.T) {
	inner := &slotStub{
		label:     "inner",
		streaming: true,
		readDelay: time.Second,
		body:      "chunk",
	}
	limited := Limit(inner, 1)
	asLimit := asLimitModel(t, limited)

	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := limited.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	cancel()
	_, _ = res.Body.Read(make([]byte, 8))
	_ = res.Body.Close()

	if asLimit.InFlight() != 0 {
		t.Fatalf("in flight = %d, want 0", asLimit.InFlight())
	}
}

func TestLimitDoubleCloseReleasesOnce(t *testing.T) {
	inner := &slotStub{label: "inner"}
	limited := Limit(inner, 1)
	asLimit := asLimitModel(t, limited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := limited.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = res.Body.Close()
	_ = res.Body.Close()

	if asLimit.InFlight() != 0 {
		t.Fatalf("in flight = %d, want 0", asLimit.InFlight())
	}
}

func TestLimitRaceReleasesLosingSlots(t *testing.T) {
	slow := &delayedTokenModel{
		label:       "slow",
		headerDelay: 0,
		tokenDelay:  50 * time.Millisecond,
		body:        "slow",
	}
	fast := &delayedTokenModel{
		label:       "fast",
		headerDelay: 10 * time.Millisecond,
		tokenDelay:  5 * time.Millisecond,
		body:        "fast",
	}

	slowLimited := Limit(slow, 1)
	fastLimited := Limit(fast, 1)

	model := Race(slowLimited, fastLimited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := readBody(t, res); got != "fast" {
		t.Fatalf("winner body = %q", got)
	}
	_ = res.Body.Close()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if asLimitModel(t, slowLimited).InFlight() == 0 &&
			asLimitModel(t, fastLimited).InFlight() == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("slots still held: slow=%d fast=%d",
		asLimitModel(t, slowLimited).InFlight(),
		asLimitModel(t, fastLimited).InFlight(),
	)
}

func TestLimitClassifyClassifierSlot(t *testing.T) {
	var classifierInvokes atomic.Int32
	classifier := &slotStub{
		label: "classifier",
		onInvoke: func() {
			classifierInvokes.Add(1)
		},
	}
	rule := &slotStub{label: "rule"}

	limitedClassifier := Limit(classifier, 1)
	model := Classify(limitedClassifier, map[string]Model{
		"rule": rule,
	}, nil)

	// Capture classifier response via ChatComplete path: return label in body.
	classifier.body = `{"choices":[{"message":{"content":"rule"}}]}`

	req, err := http.NewRequest(http.MethodPost, "/", strings.NewReader(`{"messages":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(`{"messages":[]}`)), nil
	}

	res, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()

	if asLimitModel(t, limitedClassifier).InFlight() != 0 {
		t.Fatal("classifier slot not released")
	}
}

func TestLimitDoesNotConsumePingSlot(t *testing.T) {
	inner := &slotStub{label: "inner"}
	limited := Limit(inner, 1)
	asLimit := asLimitModel(t, limited)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := limited.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	if ok, err := limited.Ping(context.Background()); err != nil || !ok {
		t.Fatalf("ping = %v, %v", ok, err)
	}

	if _, err := limited.Invoke(req); !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("got %v, want limit error", err)
	}

	_ = res.Body.Close()

	if asLimit.InFlight() != 0 {
		t.Fatal("slot still held")
	}
}

func TestHealthyIgnoresConcurrencyLimit(t *testing.T) {
	inner := &slotStub{label: "inner"}
	limited := Limit(inner, 1)
	model := Healthy(limited, time.Hour)
	startHealthy(t, model)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	first, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Invoke(req); !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("got %v, want ErrConcurrencyLimit", err)
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !healthy {
		t.Fatal("concurrency limit should not mark model unhealthy")
	}

	_ = first.Body.Close()
}

func TestLimitAroundHealthyReturnsConcurrencyAtCap(t *testing.T) {
	inner := &slotStub{
		label:     "inner",
		streaming: true,
		readDelay: 50 * time.Millisecond,
		body:      "ok",
	}
	wrapped := Healthy(inner, time.Hour)
	startHealthy(t, wrapped)

	limited := Limit(wrapped, 1)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	first, err := limited.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := limited.Invoke(req); !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("got %v, want concurrency limit", err)
	}

	_ = first.Body.Close()
}

func TestSeparateLimitExpressionsAreIndependent(t *testing.T) {
	inner := &slotStub{label: "inner"}
	a := Limit(inner, 1)
	b := Limit(inner, 1)

	req, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	resA, err := a.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	resB, err := b.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resA.Body.Close()
	_ = resB.Body.Close()
}

func readBody(t *testing.T, res *http.Response) string {
	t.Helper()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return string(body)
}
