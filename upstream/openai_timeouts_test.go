package upstream

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/compiler"
)

func TestLoadedProbeTimesOutOnHungServer(t *testing.T) {
	old := loadedProbeTimeout
	loadedProbeTimeout = 50 * time.Millisecond
	t.Cleanup(func() { loadedProbeTimeout = old })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	loaded, err := model.Loaded(context.Background())
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected loaded probe error")
	}
	if loaded {
		t.Fatal("expected loaded=false on timeout")
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("loaded probe took %v, want near %v", elapsed, loadedProbeTimeout)
	}
}

func TestLoadedProbeHonorsClientCancel(t *testing.T) {
	old := loadedProbeTimeout
	loadedProbeTimeout = time.Hour
	t.Cleanup(func() { loadedProbeTimeout = old })

	unblocked := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(unblocked)
		<-r.Context().Done()
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_, _ = model.Loaded(ctx)
		close(done)
	}()

	<-unblocked
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("loaded probe did not stop after client cancel")
	}
}

func TestLoadedProbeAllowsSlowResponseWithinTimeout(t *testing.T) {
	old := loadedProbeTimeout
	loadedProbeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { loadedProbeTimeout = old })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		time.Sleep(80 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]string{{"name": "m", "model": "m"}},
		})
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := model.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !loaded {
		t.Fatal("expected model loaded")
	}
}

func TestInvokeSucceedsWithSlowFirstToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(`{"id":"x","object":"chat.completion.chunk","choices":[{"delta":{"content":"hi"}}]}`)); err != nil {
			t.Error(err)
		}
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"choices":[{"delta":{"content":"!"}}]}`))
	}))
	defer server.Close()

	oldDial := upstreamDialTimeout
	upstreamDialTimeout = 50 * time.Millisecond
	t.Cleanup(func() { upstreamDialTimeout = oldDial })

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Body = http.NoBody

	res, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if _, err := io.ReadAll(res.Body); err != nil {
		t.Fatal(err)
	}
}

func resetUpstreamTransport() {
	upstreamClient.Transport = defaultUpstreamTransport()
}

func TestUpstreamDialTimeoutOnUnreachableHost(t *testing.T) {
	oldDial := upstreamDialTimeout
	upstreamDialTimeout = 50 * time.Millisecond
	t.Cleanup(func() {
		upstreamDialTimeout = oldDial
		resetUpstreamTransport()
	})
	resetUpstreamTransport()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: "http://" + addr + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	_, err = model.Ping(context.Background())
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected ping error")
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("ping took %v, want near dial timeout %v", elapsed, upstreamDialTimeout)
	}
}

func TestPingHonorsCallerDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	ok, err := model.Ping(ctx)
	elapsed := time.Since(start)

	if err == nil || ok {
		t.Fatalf("expected failed ping, ok=%v err=%v", ok, err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("ping took %v", elapsed)
	}
}

func TestFailoverDialTimeoutIsBounded(t *testing.T) {
	oldDial := upstreamDialTimeout
	upstreamDialTimeout = DefaultUpstreamDialTimeout
	t.Cleanup(func() {
		upstreamDialTimeout = oldDial
		resetUpstreamTransport()
	})
	resetUpstreamTransport()

	// Measure invoke failover on a closed port with default dial timeout.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// Reset client transport to pick up timeout (tests may have changed dial timeout).
	upstreamClient.Transport = defaultUpstreamTransport()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: "http://" + addr + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.Invoke(req)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected invoke error")
	}
	// Immediate "connection refused" on a closed local port; black-holed hosts hit dial timeout (~3s).
	if elapsed > DefaultUpstreamDialTimeout+time.Second {
		t.Fatalf("failover took %v, want <= %v", elapsed, DefaultUpstreamDialTimeout+time.Second)
	}
	t.Logf("failover elapsed %v (default dial timeout %v; was ~30s on black-holed hosts before)", elapsed, DefaultUpstreamDialTimeout)
}

func TestFailoverBlackholeUsesDialTimeout(t *testing.T) {
	oldDial := upstreamDialTimeout
	upstreamDialTimeout = 200 * time.Millisecond
	t.Cleanup(func() {
		upstreamDialTimeout = oldDial
		resetUpstreamTransport()
	})
	resetUpstreamTransport()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: "http://10.255.255.1:1/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	_, err = model.Invoke(req)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected invoke error")
	}
	if elapsed < 150*time.Millisecond || elapsed > time.Second {
		t.Fatalf("blackhole failover took %v, want near %v", elapsed, upstreamDialTimeout)
	}
}

func TestHealthPingRecoveryAfterTimeout(t *testing.T) {
	var hangs atomic.Bool
	hangs.Store(true)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hangs.Load() {
			<-r.Context().Done()
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	oldProbe := loadedProbeTimeout
	loadedProbeTimeout = 30 * time.Millisecond
	t.Cleanup(func() { loadedProbeTimeout = oldProbe })

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "m")
	if err != nil {
		t.Fatal(err)
	}

	pingCtx, cancel := context.WithTimeout(context.Background(), loadedProbeTimeout)
	ok, err := model.Ping(pingCtx)
	cancel()
	if err == nil || ok {
		t.Fatalf("first ping should fail, ok=%v err=%v", ok, err)
	}

	hangs.Store(false)
	ok, err = model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected recovery after server responds")
	}
}
