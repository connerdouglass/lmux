package server

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/routing"
)

type delayedSSEModel struct {
	chunks []string
	delay  time.Duration
}

func (m *delayedSSEModel) Label() string { return "sse" }

func (m *delayedSSEModel) Startup(context.Context) error { return nil }

func (m *delayedSSEModel) Ping(context.Context) (bool, error) { return true, nil }

func (m *delayedSSEModel) Loaded(context.Context) (bool, error) { return true, nil }

func (m *delayedSSEModel) Invoke(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type": []string{"text/event-stream"},
		},
		Body: &delayedSSEBody{
			chunks: m.chunks,
			delay:  m.delay,
		},
	}, nil
}

type delayedSSEBody struct {
	chunks  []string
	delay   time.Duration
	index   int
	invoked bool
}

func (b *delayedSSEBody) Read(p []byte) (int, error) {
	if !b.invoked && b.delay > 0 {
		b.invoked = true
		time.Sleep(b.delay)
	} else if b.index > 0 && b.delay > 0 {
		time.Sleep(b.delay)
	}

	if b.index >= len(b.chunks) {
		return 0, io.EOF
	}

	n := copy(p, []byte(b.chunks[b.index]))
	b.index++
	return n, nil
}

func (b *delayedSSEBody) Close() error { return nil }

func startServeModelServer(t *testing.T, model routing.Model) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		serveModel(w, r, model)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestServeModelStreamsMultipleSSEChunks(t *testing.T) {
	const chunkDelay = 40 * time.Millisecond
	model := &delayedSSEModel{
		chunks: []string{"data: one\n\n", "data: two\n\n", "data: three\n\n"},
		delay:  chunkDelay,
	}
	srv := startServeModelServer(t, model)

	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Post(
		srv.URL+"/v1/chat/completions",
		"application/json",
		strings.NewReader(`{"model":"x","messages":[]}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}

	reader := bufio.NewReader(res.Body)
	var arrivals []time.Time
	var parts []string

	start := time.Now()
	for range 3 {
		deadline := time.Now().Add(250 * time.Millisecond)
		var chunk strings.Builder

		for !strings.Contains(chunk.String(), "\n\n") {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for chunk after %s", chunk.String())
			}
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("read chunk: %v", err)
			}
			chunk.WriteString(line)
		}

		arrivals = append(arrivals, time.Now())
		parts = append(parts, strings.TrimSpace(chunk.String()))
	}

	if len(arrivals) != 3 {
		t.Fatalf("got %d chunks", len(arrivals))
	}

	if arrivals[0].Sub(start) > chunkDelay+30*time.Millisecond {
		t.Fatalf("first chunk too late: %v", arrivals[0].Sub(start))
	}

	for i := 1; i < len(arrivals); i++ {
		gap := arrivals[i].Sub(arrivals[i-1])
		if gap < chunkDelay/2 {
			t.Fatalf("chunk %d arrived too soon after prior chunk: %v", i+1, gap)
		}
	}

	full, err := io.ReadAll(reader)
	if err != nil && err != io.EOF {
		t.Fatalf("unexpected trailing read: %v", err)
	}
	if len(full) != 0 {
		t.Fatalf("unexpected trailing data: %q", full)
	}

	body := strings.Join(parts, "")
	for _, want := range []string{"data: one", "data: two", "data: three"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body %q missing %q", body, want)
		}
	}
}

func TestServeModelPanicDuringStreamAbortsConnection(t *testing.T) {
	model := &serveStub{
		label: "panic-stream",
		body: &panicReader{
			data:   []byte("partial-"),
			panics: true,
		},
	}
	srv := startServeModelServer(t, model)

	res, err := http.Post(
		srv.URL+"/v1/chat/completions",
		"application/json",
		bytes.NewReader([]byte(`{"model":"x","messages":[]}`)),
	)
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
			return
		}
		var op *net.OpError
		if errors.As(err, &op) {
			return
		}
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = res.Body.Close() }()

	first := make([]byte, 8)
	n, err := res.Body.Read(first)
	if err != nil {
		t.Fatalf("first read: %v", err)
	}
	if string(first[:n]) != "partial-" {
		t.Fatalf("first read = %q", first[:n])
	}

	_, err = res.Body.Read(make([]byte, 8))
	if err == nil {
		t.Fatal("expected read error after stream panic")
	}
}
