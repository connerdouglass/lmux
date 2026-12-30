package routing

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type panicCloser struct{}

func (panicCloser) Read([]byte) (int, error) { return 0, io.EOF }

func (panicCloser) Close() error {
	panic("close panic")
}

func TestReleaseOnCloseRunsReleaseWhenInnerClosePanics(t *testing.T) {
	var releases atomic.Int32
	body := ReleaseOnClose(&panicCloser{}, func() {
		releases.Add(1)
	})

	func() {
		defer func() {
			if p := recover(); p == nil {
				t.Fatal("expected close to panic")
			}
		}()
		_ = body.Close()
	}()

	if releases.Load() != 1 {
		t.Fatalf("release count = %d, want 1", releases.Load())
	}
}

func TestLimitReleasesSlotWhenClosePanics(t *testing.T) {
	inner := &staticResponseStub{body: &panicCloser{}}
	limited := Limit(inner, 1)
	asLimit := limited.(*limitModel)

	req, err := http.NewRequest(http.MethodPost, "/", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}

	res, err := limited.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}

	func() {
		defer func() {
			if p := recover(); p == nil {
				t.Fatal("expected body close to panic")
			}
		}()
		_ = res.Body.Close()
	}()

	if asLimit.InFlight() != 0 {
		t.Fatal("slot not released after panicking close")
	}
}

type staticResponseStub struct {
	body io.ReadCloser
}

func (m *staticResponseStub) Label() string { return "static" }

func (m *staticResponseStub) Startup(context.Context) error { return nil }

func (m *staticResponseStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *staticResponseStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *staticResponseStub) Invoke(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       m.body,
	}, nil
}

func TestCloseBodyRecoversClosePanic(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		CloseBody(&panicCloser{})
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("CloseBody hung")
	}
}
