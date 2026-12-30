package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/connerdouglass/lmux/routing"
)

type panicCloseBody struct {
	read bool
}

func (b *panicCloseBody) Read(p []byte) (int, error) {
	if !b.read {
		b.read = true
		return copy(p, []byte("x")), nil
	}
	return 0, io.EOF
}

func (panicCloseBody) Close() error { panic("close panic") }

type panicCloseModel struct{}

func (panicCloseModel) Label() string { return "panic-close" }

func (panicCloseModel) Startup(context.Context) error { return nil }

func (panicCloseModel) Ping(context.Context) (bool, error) { return true, nil }

func (panicCloseModel) Loaded(context.Context) (bool, error) { return true, nil }

func (panicCloseModel) Invoke(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       &panicCloseBody{},
	}, nil
}

func TestServeModelBodyClosePanicReleasesLimitSlot(t *testing.T) {
	limited := routing.Limit(panicCloseModel{}, 1)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Fatal("expected connection abort after close panic")
			}
		}()
		serveModel(rec, req, limited)
	}()

	req2, err := http.NewRequest(http.MethodPost, "/", nil)
	if err != nil {
		t.Fatal(err)
	}

	res2, err := limited.Invoke(req2)
	if err != nil {
		t.Fatalf("slot not released after body close panic: %v", err)
	}
	func() {
		defer func() { _ = recover() }()
		_ = res2.Body.Close()
	}()
}
