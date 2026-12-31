package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/metrics"
)

type ttftStreamStub struct {
	upstream string
	delay    time.Duration
}

func (m *ttftStreamStub) Label() string { return "stub" }

func (m *ttftStreamStub) Startup(_ context.Context) error { return nil }

func (m *ttftStreamStub) Ping(_ context.Context) (bool, error) { return true, nil }

func (m *ttftStreamStub) Loaded(_ context.Context) (bool, error) { return true, nil }

func (m *ttftStreamStub) Invoke(*http.Request) (*http.Response, error) {
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n"))
		time.Sleep(m.delay)
		_, _ = pw.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
		_, _ = pw.Write([]byte("data: [DONE]\n\n"))
		_ = pw.Close()
	}()
	header := http.Header{"Content-Type": []string{"text/event-stream"}}
	header.Set(metrics.ServingUpstreamHeader, m.upstream)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       pr,
	}, nil
}

func TestClientTimeToFirstTokenReflectsContentDelay(t *testing.T) {
	metrics.RegisterMetrics()
	const delay = 80 * time.Millisecond
	stub := &ttftStreamStub{upstream: "gaming_a", delay: delay}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req = req.WithContext(metrics.WithPublicModel(req.Context(), "demo"))

	serveModel(rec, req, stub)

	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	var count uint64
	for _, family := range families {
		if family.GetName() != "lmux_time_to_first_token_seconds" {
			continue
		}
		for _, sample := range family.GetMetric() {
			h := sample.GetHistogram()
			if h == nil {
				continue
			}
			sum += h.GetSampleSum()
			count += h.GetSampleCount()
		}
	}
	if count != 1 {
		t.Fatalf("TTFT sample count = %d, want 1", count)
	}
	if sum < delay.Seconds()*0.5 {
		t.Fatalf("TTFT sample sum %v too small; want at least ~%v", sum, delay.Seconds())
	}
}
