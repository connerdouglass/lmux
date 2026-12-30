package routing

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type delayedTokenModel struct {
	label       string
	headerDelay time.Duration
	tokenDelay  time.Duration
	body        string
	invokeOnce  sync.Once
	invoked     bool
}

func (m *delayedTokenModel) Label() string { return m.label }

func (m *delayedTokenModel) Startup(context.Context) error { return nil }

func (m *delayedTokenModel) Ping(context.Context) (bool, error) { return true, nil }

func (m *delayedTokenModel) Loaded(context.Context) (bool, error) { return true, nil }

func (m *delayedTokenModel) Invoke(req *http.Request) (*http.Response, error) {
	m.invokeOnce.Do(func() { m.invoked = true })

	if m.headerDelay > 0 {
		timer := time.NewTimer(m.headerDelay)
		defer timer.Stop()
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-timer.C:
		}
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body: &delayedBody{
			ctx:   req.Context(),
			delay: m.tokenDelay,
			data:  []byte(m.body),
		},
	}, nil
}

type delayedBody struct {
	ctx     context.Context
	delay   time.Duration
	data    []byte
	started bool
	offset  int
}

func (b *delayedBody) Read(p []byte) (int, error) {
	if !b.started {
		b.started = true
		if b.delay > 0 {
			timer := time.NewTimer(b.delay)
			defer timer.Stop()
			select {
			case <-b.ctx.Done():
				return 0, b.ctx.Err()
			case <-timer.C:
			}
		}
	}

	if b.offset >= len(b.data) {
		return 0, io.EOF
	}

	n := copy(p, b.data[b.offset:])
	b.offset += n
	return n, nil
}

func (b *delayedBody) Close() error { return nil }

func TestRaceWaitsForFirstToken(t *testing.T) {
	slowBody := &delayedTokenModel{
		label:       "headers-first",
		headerDelay: 0,
		tokenDelay:  80 * time.Millisecond,
		body:        "slow-token",
	}
	fastToken := &delayedTokenModel{
		label:       "token-first",
		headerDelay: 10 * time.Millisecond,
		tokenDelay:  10 * time.Millisecond,
		body:        "fast-token",
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Race(slowBody, fastToken).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fast-token" {
		t.Fatalf("expected winner body %q, got %q", "fast-token", body)
	}
}

func TestRaceReplaysFirstToken(t *testing.T) {
	model := &delayedTokenModel{
		label: "only",
		body:  "hello world",
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Race(model).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hello world" {
		t.Fatalf("expected full body %q, got %q", "hello world", body)
	}
}

func TestRaceRejectsEmptyBody(t *testing.T) {
	empty := &delayedTokenModel{
		label: "empty",
		body:  "",
	}
	ok := &delayedTokenModel{
		label:      "ok",
		tokenDelay: 20 * time.Millisecond,
		body:       "token",
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Race(empty, ok).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "token" {
		t.Fatalf("expected fallback winner body %q, got %q", "token", body)
	}
}

func TestAwaitFirstTokenRejectsEmptyBody(t *testing.T) {
	res := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("")),
	}

	_, err := awaitFirstToken(res)
	if err != ErrInvalidResponse {
		t.Fatalf("expected invalid response, got %v", err)
	}
}
