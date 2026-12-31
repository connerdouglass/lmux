package upstream

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/metrics"
)

func TestUpstreamTimeToFirstTokenMeasuresStreamDelay(t *testing.T) {
	metrics.RegisterMetrics()
	const delay = 60 * time.Millisecond

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(delay)
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"token\"}}]}\n\n")
	}))
	t.Cleanup(srv.Close)

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "gaming_a",
		BaseURL: srv.URL + "/v1",
	}, "llama")
	if err != nil {
		t.Fatal(err)
	}

	payload := strings.NewReader(`{"model":"demo","messages":[{"role":"user","content":"hi"}],"stream":true}`)
	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", payload)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(`{"model":"demo","messages":[{"role":"user","content":"hi"}],"stream":true}`)), nil
	}

	res, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)

	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	var count uint64
	for _, family := range families {
		if family.GetName() != "lmux_upstream_time_to_first_token_seconds" {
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
		t.Fatalf("upstream TTFT count = %d, want 1", count)
	}
	if sum < delay.Seconds()*0.5 {
		t.Fatalf("upstream TTFT sum %v too small; want ~%v", sum, delay.Seconds())
	}
}

func TestUpstreamTimeToFirstTokenIncludesHeaderWait(t *testing.T) {
	metrics.RegisterMetrics()
	const headerDelay = time.Second
	const contentDelay = 500 * time.Millisecond

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(headerDelay)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(contentDelay)
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"token\"}}]}\n\n")
	}))
	t.Cleanup(srv.Close)

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "gaming_hdr",
		BaseURL: srv.URL + "/v1",
	}, "llama")
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"demo","messages":[{"role":"user","content":"hi"}],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(`{"model":"demo","messages":[{"role":"user","content":"hi"}],"stream":true}`)), nil
	}

	res, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, res.Body)

	sum, count := upstreamTTFTSumCount("gaming_hdr", "llama")
	if count != 1 {
		t.Fatalf("upstream TTFT count = %d, want 1", count)
	}
	want := (headerDelay + contentDelay).Seconds()
	if sum < want*0.75 {
		t.Fatalf("upstream TTFT sum %v, want at least ~%v (headers + content delay)", sum, want)
	}
}

func upstreamTTFTSumCount(upstream, upstreamModel string) (sum float64, count uint64) {
	families, err := metrics.Registry.Gather()
	if err != nil {
		return 0, 0
	}
	for _, family := range families {
		if family.GetName() != "lmux_upstream_time_to_first_token_seconds" {
			continue
		}
		for _, sample := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range sample.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["upstream"] != upstream || labels["upstream_model"] != upstreamModel {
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
