package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/routing"
	"github.com/connerdouglass/lmux/upstream"
)

func TestReloadControlSocket(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	configA := writeUpstreamConfig(t, dir, "a.conf", "alpha")
	configB := writeUpstreamConfig(t, dir, "b.conf", "beta")

	socket := filepath.Join(dir, "lmux.sock")
	srv := startReloadableServer(t, socket, configA)

	client := &http.Client{Timeout: 2 * time.Second}
	body, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
	})
	res, err := client.Post(fmt.Sprintf("http://%s/v1/chat/completions", srv.Addr), "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.Contains(string(payload), "alpha") {
		t.Fatalf("expected alpha upstream, got %s", payload)
	}

	reloadResp := postReload(t, socket, configB)
	if !reloadResp.OK {
		t.Fatalf("reload failed: %s", reloadResp.Error)
	}

	res, err = client.Post(fmt.Sprintf("http://%s/v1/chat/completions", srv.Addr), "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.Contains(string(payload), "beta") {
		t.Fatalf("expected beta upstream after reload, got %s", payload)
	}

}

func TestReloadFailedKeepsOldConfig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	good := writeUpstreamConfig(t, dir, "good.conf", "good-token")
	bad := filepath.Join(dir, "bad.conf")
	if err := os.WriteFile(bad, []byte("this is not valid lmux config"), 0o600); err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(dir, "lmux.sock")
	srv := startReloadableServer(t, socket, good)

	fail := postReload(t, socket, bad)
	if fail.OK {
		t.Fatal("expected reload failure")
	}

	client := &http.Client{Timeout: 2 * time.Second}
	body, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
	})
	res, err := client.Post(fmt.Sprintf("http://%s/v1/chat/completions", srv.Addr), "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !strings.Contains(string(payload), "good-token") {
		t.Fatalf("expected service to continue with previous config, got %s", payload)
	}
}

func TestReloadGenerationSwapStreaming(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	enterSlow := make(chan struct{})
	releaseSlow := make(chan struct{})

	slow := httptestUpstreamToken(t, "slow-old", func(w http.ResponseWriter, r *http.Request) {
		enterSlow <- struct{}{}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"slow-old\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-releaseSlow
		_, _ = fmt.Fprintf(w, "data: [DONE]\n\n")
		w.(http.Flusher).Flush()
	})
	fast := httptestUpstreamToken(t, "fast-new", nil)

	config1 := writeUpstreamURLConfig(t, dir, "one.conf", slow.URL, "slow-old")
	config2 := writeUpstreamURLConfig(t, dir, "two.conf", fast.URL, "fast-new")
	socket := filepath.Join(dir, "lmux.sock")
	apiSrv := startReloadableServer(t, socket, config1)

	streamBody, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
		"stream":   true,
	})

	firstDone := make(chan string, 1)
	go func() {
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr), bytes.NewReader(streamBody))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			firstDone <- err.Error()
			return
		}
		payload, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		firstDone <- string(payload)
	}()

	<-enterSlow

	reload := postReload(t, socket, config2)
	if !reload.OK {
		t.Fatalf("reload failed: %s", reload.Error)
	}

	newBody, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
	})
	newRes, err := http.DefaultClient.Post(
		fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr),
		"application/json",
		bytes.NewReader(newBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	newPayload, _ := io.ReadAll(newRes.Body)
	_ = newRes.Body.Close()
	if !strings.Contains(string(newPayload), "fast-new") {
		t.Fatalf("new request should use generation 2 upstream, got %s", newPayload)
	}

	releaseSlow <- struct{}{}
	firstPayload := <-firstDone
	if !strings.Contains(firstPayload, "slow-old") {
		t.Fatalf("in-flight stream should finish on generation 1 upstream, got %s", firstPayload)
	}
}

func TestReloadDoesNotLeakProbeGoroutines(t *testing.T) {
	before := runtime.NumGoroutine()
	dir := t.TempDir()
	path := writeUpstreamConfig(t, dir, "steady.conf", "steady")
	socket := filepath.Join(dir, "lmux.sock")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	comp, _ := compiler.New(compiler.Options{UpstreamFactory: upstream.NewOpenAIModel})
	program, hash, _ := loadProgram(path, comp)
	listener, _ := net.Listen("tcp", "127.0.0.1:0")
	srv, _ := NewWithOptions(ctx, Options{
		PublicModels:   program.PublicModels,
		OpenAIListener: listener,
		MetricsAddr:    "127.0.0.1:0",
		ControlSocket:  socket,
		ConfigPath:     path,
		Compiler:       comp,
		ConfigHash:     hash,
	})
	done := make(chan struct{})
	go func() {
		_ = srv.Run(ctx)
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := net.Dial("unix", socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("socket not ready")
		}
		time.Sleep(10 * time.Millisecond)
	}

	for i := 0; i < 3; i++ {
		if resp := postReload(t, socket, ""); !resp.OK {
			t.Fatalf("reload %d failed: %s", i, resp.Error)
		}
	}

	cancel()
	<-done
	time.Sleep(100 * time.Millisecond)
	after := runtime.NumGoroutine()
	if after > before+15 {
		t.Fatalf("goroutines grew too much: before=%d after=%d", before, after)
	}
}

func TestReloadFreshLimitDoesNotBlockOnOldInFlight(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	enter := make(chan struct{}, 4)
	release := make(chan struct{})

	slow := httptestUpstreamToken(t, "slow", func(w http.ResponseWriter, r *http.Request) {
		enter <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"slow"}}]}`))
	})
	fast := httptestUpstreamToken(t, "fast", nil)

	limited := fmt.Sprintf(`
upstream slow_up {
    baseurl = %q
    apikey = ""
}
upstream fast_up {
    baseurl = %q
    apikey = ""
}
public model assistant = priority(
    limit(slow_up["m"], 1),
    fast_up["m"],
)
`, slow.URL, fast.URL)

	path := filepath.Join(dir, "limit.conf")
	if err := os.WriteFile(path, []byte(limited), 0o600); err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(dir, "lmux.sock")
	apiSrv := startReloadableServer(t, socket, path)

	body, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
	})

	go func() {
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
	}()

	<-enter

	secondRes, err := http.DefaultClient.Post(
		fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}
	secondPayload, _ := io.ReadAll(secondRes.Body)
	_ = secondRes.Body.Close()
	if !strings.Contains(string(secondPayload), "fast") {
		t.Fatalf("expected fast fallback while slot held, got %s", secondPayload)
	}

	reload := postReload(t, socket, path)
	if !reload.OK {
		t.Fatalf("reload failed: %s", reload.Error)
	}

	thirdDone := make(chan struct{})
	var thirdPayload []byte
	go func() {
		defer close(thirdDone)
		res, err := http.DefaultClient.Post(
			fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr),
			"application/json",
			bytes.NewReader(body),
		)
		if err != nil {
			return
		}
		thirdPayload, _ = io.ReadAll(res.Body)
		_ = res.Body.Close()
	}()

	select {
	case <-enter:
	case <-time.After(2 * time.Second):
		t.Fatal("expected new-generation request to reach slow upstream")
	}

	close(release)
	<-thirdDone
	if !strings.Contains(string(thirdPayload), "slow") {
		t.Fatalf("new generation should route to slow with a fresh limit, got %s", thirdPayload)
	}
}

func TestFailedReloadDoesNotApplyStagedLimitCapacity(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	entered := make(chan struct{}, 4)
	release := make(chan struct{})

	slow := httptestUpstreamToken(t, "slow", func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"slow"}}]}`))
	})

	good := fmt.Sprintf(`
upstream slow_up {
    baseurl = %q
    apikey = ""
}
public model assistant = limit(slow_up["m"], 1)
`, slow.URL)
	goodPath := filepath.Join(dir, "good.conf")
	if err := os.WriteFile(goodPath, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}

	bad := fmt.Sprintf(`
upstream slow_up {
    baseurl = %q
    apikey = ""
}
public model assistant = limit(slow_up["m"], 5)
public model broken = missing["x"]
`, slow.URL)
	badPath := filepath.Join(dir, "bad.conf")
	if err := os.WriteFile(badPath, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(dir, "lmux.sock")
	apiSrv := startReloadableServer(t, socket, goodPath)

	body, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
	})

	go func() {
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
	}()

	<-entered

	fail := postReload(t, socket, badPath)
	if fail.OK {
		t.Fatal("expected failed reload")
	}

	secondBlocked := make(chan struct{})
	go func() {
		res, err := http.DefaultClient.Post(
			fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr),
			"application/json",
			bytes.NewReader(body),
		)
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
		close(secondBlocked)
	}()

	select {
	case <-entered:
		t.Fatal("second request should not reach slow upstream while limit max is still 1")
	case <-time.After(300 * time.Millisecond):
	}

	release <- struct{}{}
	<-secondBlocked
}

func TestReloadLimitCarryOver(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	enter := make(chan struct{}, 4)
	release := make(chan struct{})

	slow := httptestUpstreamToken(t, "slow", func(w http.ResponseWriter, r *http.Request) {
		enter <- struct{}{}
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"slow"}}]}`))
	})
	fast := httptestUpstreamToken(t, "fast", nil)

	limited := fmt.Sprintf(`
upstream slow_up {
    baseurl = %q
    apikey = ""
}
upstream fast_up {
    baseurl = %q
    apikey = ""
}
public model assistant = priority(
    limit(slow_up["m"], 1),
    fast_up["m"],
)
`, slow.URL, fast.URL)

	path := filepath.Join(dir, "limit.conf")
	if err := os.WriteFile(path, []byte(limited), 0o600); err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(dir, "lmux.sock")
	apiSrv := startReloadableServer(t, socket, path)

	body, _ := json.Marshal(map[string]any{
		"model":    "assistant",
		"messages": []any{map[string]string{"role": "user", "content": "hi"}},
	})

	go func() {
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
		}
	}()

	<-enter

	secondRes, err := http.DefaultClient.Post(
		fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}
	secondPayload, _ := io.ReadAll(secondRes.Body)
	_ = secondRes.Body.Close()
	if !strings.Contains(string(secondPayload), "fast") {
		t.Fatalf("expected fast fallback while slot held, got %s", secondPayload)
	}

	reload := postReload(t, socket, path)
	if !reload.OK {
		t.Fatalf("reload failed: %s", reload.Error)
	}

	thirdRes, err := http.DefaultClient.Post(
		fmt.Sprintf("http://%s/v1/chat/completions", apiSrv.Addr),
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatal(err)
	}
	thirdPayload, _ := io.ReadAll(thirdRes.Body)
	_ = thirdRes.Body.Close()
	if !strings.Contains(string(thirdPayload), "fast") {
		t.Fatalf("limit slot should carry across reload while in-flight, got %s", thirdPayload)
	}

	release <- struct{}{}
}

type reloadHTTPResponse struct {
	OK    bool
	Error string
}

func postReload(t *testing.T, socket, configPath string) reloadHTTPResponse {
	t.Helper()

	body := map[string]string{}
	if configPath != "" {
		body["config"] = configPath
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, "http://unix"+ControlReloadPath, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := http.Client{
		Transport: &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return net.Dial("unix", socket)
			},
		},
		Timeout: 10 * time.Second,
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)

	var parsed struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &parsed)
	return reloadHTTPResponse{OK: parsed.OK && res.StatusCode < 400, Error: parsed.Error}
}

type runningReloadServer struct {
	Addr string
	done chan struct{}
}

func startReloadableServer(t *testing.T, socket, configPath string) *runningReloadServer {
	t.Helper()

	limitRegistry := routing.NewLimitRegistry()
	healthRegistry := routing.NewHealthRegistry()
	comp, err := compiler.New(compiler.Options{
		UpstreamFactory: upstream.NewOpenAIModel,
		LimitRegistry:   limitRegistry,
		HealthRegistry:  healthRegistry,
	})
	if err != nil {
		t.Fatal(err)
	}

	program, configHash, err := loadProgram(configPath, comp)
	if err != nil {
		t.Fatal(err)
	}
	limitRegistry.SetActiveLimits(routing.CollectLimitIdentities(program.PublicModels))

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	srv, err := NewWithOptions(ctx, Options{
		PublicModels:   program.PublicModels,
		Addr:           listener.Addr().String(),
		OpenAIListener: listener,
		MetricsAddr:    "127.0.0.1:0",
		ControlSocket:  socket,
		ConfigPath:     configPath,
		Compiler:       comp,
		ConfigHash:     configHash,
	})
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = srv.Run(ctx)
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := net.Dial("unix", socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("control socket did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}

	return &runningReloadServer{Addr: listener.Addr().String(), done: done}
}

func writeUpstreamConfig(t *testing.T, dir, name, token string) string {
	t.Helper()
	up := httptestUpstreamToken(t, token, nil)
	return writeUpstreamURLConfig(t, dir, name, up.URL, token)
}

func writeUpstreamURLConfig(t *testing.T, dir, name, baseURL, token string) string {
	t.Helper()
	source := fmt.Sprintf(`
upstream mock {
    baseurl = %q
    apikey = ""
}
public model assistant = mock["%s"]
`, baseURL, token)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func httptestUpstreamToken(t *testing.T, token string, hook func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hook != nil {
			hook(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": token}},
			},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}
