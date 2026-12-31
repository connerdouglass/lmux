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

	beforeSum, beforeCount := clientTTFTSumCount("demo", "gaming_a")
	serveModel(rec, req, stub)

	sum, count := clientTTFTSumCount("demo", "gaming_a")
	if count-beforeCount != 1 {
		t.Fatalf("TTFT sample count = %d, want 1 new sample", count-beforeCount)
	}
	sum -= beforeSum
	if sum < delay.Seconds()*0.5 {
		t.Fatalf("TTFT sample sum %v too small; want at least ~%v", sum, delay.Seconds())
	}
}

func clientTTFTSumCount(model, upstream string) (sum float64, count uint64) {
	families, err := metrics.Registry.Gather()
	if err != nil {
		return 0, 0
	}
	for _, family := range families {
		if family.GetName() != "lmux_time_to_first_token_seconds" {
			continue
		}
		for _, sample := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range sample.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["model"] != model || labels["upstream"] != upstream {
				continue
			}
			if h := sample.GetHistogram(); h != nil {
				sum += h.GetSampleSum()
				count += h.GetSampleCount()
			}
		}
	}
	return sum, count
}
