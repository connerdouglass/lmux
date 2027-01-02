package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/connerdouglass/lmux/routing"
)

type serveStub struct {
	label       string
	panicInvoke bool
	body        *panicReader
	release     func()
	invokes     atomic.Int32
}

func (m *serveStub) Label() string { return m.label }

func (m *serveStub) Startup(context.Context) error { return nil }

func (m *serveStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *serveStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *serveStub) Invoke(*http.Request) (*http.Response, error) {
	m.invokes.Add(1)
	if m.panicInvoke {
		panic("invoke panic")
	}

	body := m.body
	if body == nil {
		body = &panicReader{data: []byte("ok")}
	}

	var wrapped io.ReadCloser = body
	if m.release != nil {
		wrapped = routing.ReleaseOnClose(body, m.release)
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       wrapped,
	}, nil
}

type panicReader struct {
	data     []byte
	offset   int
	panics   bool
	panicked atomic.Bool
}

func (r *panicReader) Read(p []byte) (int, error) {
	if r.panics && r.offset > 0 && r.panicked.CompareAndSwap(false, true) {
		panic("stream panic")
	}
	if r.offset >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.offset:])
	r.offset += n
	return n, nil
}

func (r *panicReader) Close() error { return nil }

func TestServeModelPanicBeforeHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	serveModel(rec, req, &serveStub{label: "panic", panicInvoke: true})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "internal_error") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestServeModelPanicDuringStream(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	var abort any
	func() {
		defer func() {
			abort = recover()
		}()
		serveModel(rec, req, &serveStub{
			label: "panic-stream",
			body:  &panicReader{data: []byte("partial-"), panics: true},
		})
	}()

	if abort != http.ErrAbortHandler {
		t.Fatalf("got panic %v, want ErrAbortHandler", abort)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (headers already sent)", rec.Code)
	}
	if got := rec.Body.String(); got != "partial-" {
		t.Fatalf("body = %q, want partial prefix before abort", got)
	}
}

func TestServeModelReleasesSlotOnPanic(t *testing.T) {
	var releases atomic.Int32
	inner := &serveStub{
		label: "inner",
		release: func() {
			releases.Add(1)
		},
		body: &panicReader{data: []byte("x"), panics: true},
	}

	limited := routing.Limit(inner, 1)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	func() {
		defer func() { _ = recover() }()
		serveModel(rec, req, limited)
	}()

	req2, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := limited.Invoke(req2)
	if err != nil {
		t.Fatalf("expected slot to be free after panic: %v", err)
	}
	_ = res2.Body.Close()
}
