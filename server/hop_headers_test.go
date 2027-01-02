package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

type hopHeadersStub struct{}

func (hopHeadersStub) Label() string                        { return "hop" }
func (hopHeadersStub) Startup(context.Context) error        { return nil }
func (hopHeadersStub) Ping(context.Context) (bool, error)   { return true, nil }
func (hopHeadersStub) Loaded(context.Context) (bool, error) { return true, nil }

func (hopHeadersStub) Invoke(*http.Request) (*http.Response, error) {
	header := http.Header{}
	header.Set("Content-Type", "text/plain")
	header.Set("X-End-To-End", "preserve-me")
	header.Set(metrics.ServingUpstreamHeader, "upstream-a")
	header.Set("Keep-Alive", "timeout=5")
	header.Set("Connection", "X-Hop-Nominated, Keep-Alive")
	header.Set("X-Hop-Nominated", "drop-me")
	header.Set("Upgrade", "h2c")
	header.Set("TE", "trailers")
	header.Set("Transfer-Encoding", "chunked")
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func TestServeModelStripsHopByHopResponseHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	serveModel(rec, req, hopHeadersStub{})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	for _, name := range []string{
		"Keep-Alive",
		"Connection",
		"X-Hop-Nominated",
		"Upgrade",
		"TE",
		"Transfer-Encoding",
		metrics.ServingUpstreamHeader,
	} {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("header %s = %q, want stripped", name, got)
		}
	}
	if got := rec.Header().Get("X-End-To-End"); got != "preserve-me" {
		t.Errorf("X-End-To-End = %q, want %q", got, "preserve-me")
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain" {
		t.Errorf("Content-Type = %q, want %q", got, "text/plain")
	}
}
