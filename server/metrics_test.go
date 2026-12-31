package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

type streamServeStub struct {
	chunks []string
}

func (m *streamServeStub) Label() string { return "stream" }

func (m *streamServeStub) Startup(context.Context) error { return nil }

func (m *streamServeStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *streamServeStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *streamServeStub) Invoke(*http.Request) (*http.Response, error) {
	pr, pw := io.Pipe()
	go func() {
		for _, chunk := range m.chunks {
			_, _ = pw.Write([]byte(chunk))
			time.Sleep(2 * time.Millisecond)
		}
		_ = pw.Close()
	}()
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       pr,
	}, nil
}

func TestServeModelStreamingRecordsRequestMetrics(t *testing.T) {
	stubStream := &streamServeStub{chunks: []string{"data: {}\n\n", "data: [DONE]\n\n"}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	counter := metrics.RequestsTotal.WithLabelValues("demo", "2xx")
	before := metrics.CollectorValue(counter)

	serveModel(rec, req, stubStream)

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatal("expected completed request counter increment for stream")
	}
	if rec.Body.Len() == 0 {
		t.Fatal("expected streamed body")
	}

	inflight := metrics.InflightRequests.WithLabelValues("demo")
	if metrics.CollectorValue(inflight) != 0 {
		t.Fatalf("inflight = %v, want 0 after request finished", metrics.CollectorValue(inflight))
	}
}

func TestRejectedChatRequestRecordsUnknownModel(t *testing.T) {
	srv := &server{publicModels: map[string]routing.Model{}}

	body, _ := json.Marshal(map[string]any{"model": "missing", "messages": []any{}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	counter := metrics.RequestsTotal.WithLabelValues("missing", "4xx")
	before := metrics.CollectorValue(counter)

	srv.httpPostChatCompletions(rec, req)

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected rejected unknown model counter increment")
	}
}

func TestHTTPPostChatCompletionsIncrementsRequestCounter(t *testing.T) {
	model := &serveStub{
		label: "ok",
		body:  &panicReader{data: []byte(`ok`)},
	}
	srv := &server{publicModels: map[string]routing.Model{"demo": model}}

	body, _ := json.Marshal(map[string]any{"model": "demo", "messages": []any{}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))

	counter := metrics.RequestsTotal.WithLabelValues("demo", "2xx")
	before := metrics.CollectorValue(counter)

	srv.httpPostChatCompletions(rec, req)

	if metrics.CollectorValue(counter) != before+1 {
		t.Fatalf("expected request counter increment")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}
