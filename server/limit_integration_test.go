package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/routing"
)

func TestLimitSlowUpstreamFallsBackWhenSlotTaken(t *testing.T) {
	t.Parallel()

	slowEntered := make(chan struct{}, 4)
	allowSlow := make(chan struct{})

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slowEntered <- struct{}{}
		<-allowSlow

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"slow"}}]}`))
	}))
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": "fallback"}},
			},
		})
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(fast.Close)

	config := mustCompileLimitConfig(t, slow.URL, fast.URL)
	srv := startTestLmux(t, config)

	body := []byte(`{"model":"assistant","messages":[{"role":"user","content":"hi"}],"stream":true}`)

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Errorf("first request: %v", err)
			return
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}()

	<-slowEntered

	secondReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions", bytes.NewReader(body))
	secondReq.Header.Set("Content-Type", "application/json")
	secondRes, err := http.DefaultClient.Do(secondReq)
	if err != nil {
		t.Fatal(err)
	}
	secondPayload, _ := io.ReadAll(secondRes.Body)
	_ = secondRes.Body.Close()

	if !strings.Contains(string(secondPayload), "fallback") {
		t.Fatalf("expected fallback response, got %s", secondPayload)
	}

	allowSlow <- struct{}{}
	<-firstDone

	thirdDone := make(chan []byte, 1)
	go func() {
		thirdReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions", bytes.NewReader(body))
		thirdReq.Header.Set("Content-Type", "application/json")
		thirdRes, err := http.DefaultClient.Do(thirdReq)
		if err != nil {
			t.Errorf("third request: %v", err)
			close(thirdDone)
			return
		}
		payload, _ := io.ReadAll(thirdRes.Body)
		_ = thirdRes.Body.Close()
		thirdDone <- payload
	}()

	<-slowEntered
	allowSlow <- struct{}{}

	select {
	case thirdPayload := <-thirdDone:
		if thirdPayload == nil {
			t.Fatal("third request failed")
		}
		if !strings.Contains(string(thirdPayload), "slow") {
			t.Fatalf("expected slow response after slot freed, got %s", thirdPayload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for third request")
	}
}

func TestLimitReleasesSlotOnClientDisconnect(t *testing.T) {
	t.Parallel()

	slowActive := 0
	var slowMu sync.Mutex

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slowMu.Lock()
		slowActive++
		slowMu.Unlock()
		defer func() {
			slowMu.Lock()
			slowActive--
			slowMu.Unlock()
		}()

		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		for {
			select {
			case <-r.Context().Done():
				return
			default:
				_, _ = w.Write([]byte("data: x\n\n"))
				flusher.Flush()
				time.Sleep(20 * time.Millisecond)
			}
		}
	}))
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"fallback"}}]}`))
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(fast.Close)

	config := mustCompileLimitConfig(t, slow.URL, fast.URL)
	srv := startTestLmux(t, config)

	body := []byte(`{"model":"assistant","messages":[],"stream":true}`)

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(40 * time.Millisecond)
	cancel()
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		slowMu.Lock()
		active := slowActive
		slowMu.Unlock()
		if active == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("slot not released after client disconnect")
}

func mustCompileLimitConfig(t *testing.T, slowURL, fastURL string) map[string]routing.Model {
	t.Helper()

	source := `
		upstream slow {
			baseurl = "` + slowURL + `/v1"
		}
		upstream fast {
			baseurl = "` + fastURL + `/v1"
		}

		public model assistant = priority(
			limit(slow["slow-model"], 1),
			fast["fast-model"],
		)
	`

	config, err := dsl.ParseConfig(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}

	comp, err := compiler.New(compiler.Options{
		UpstreamFactory: testUpstreamFactory,
	})
	if err != nil {
		t.Fatal(err)
	}

	program, err := comp.Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	return program.PublicModels
}

func testUpstreamFactory(cfg compiler.UpstreamConfig, name string) (routing.Model, error) {
	return routing.Label(cfg.Name, &compilerUpstream{cfg: cfg, model: name}), nil
}

type compilerUpstream struct {
	cfg   compiler.UpstreamConfig
	model string
}

func (u *compilerUpstream) Label() string { return u.model }

func (u *compilerUpstream) Startup(context.Context) error { return nil }

func (u *compilerUpstream) Ping(context.Context) (bool, error) { return true, nil }

func (u *compilerUpstream) Loaded(context.Context) (bool, error) { return true, nil }

func (u *compilerUpstream) Invoke(req *http.Request) (*http.Response, error) {
	target := strings.TrimSuffix(u.cfg.BaseURL, "/v1") + "/v1/chat/completions"
	proxy, err := http.NewRequestWithContext(req.Context(), http.MethodPost, target, req.Body)
	if err != nil {
		return nil, err
	}
	proxy.Header = req.Header.Clone()
	proxy.ContentLength = req.ContentLength
	proxy.GetBody = req.GetBody

	return http.DefaultClient.Do(proxy)
}

func startTestLmux(t *testing.T, models map[string]routing.Model) *httptest.Server {
	t.Helper()

	ctx := context.Background()
	for _, model := range models {
		if err := model.Startup(ctx); err != nil {
			t.Fatal(err)
		}
	}

	inner := http.NewServeMux()
	inner.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		body, err := readBodyAndModel(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		r.GetBody = func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(body.rawMessage)), nil
		}
		r.Body, _ = r.GetBody()
		model, ok := models[body.model]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		serveModel(w, r, model)
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewUnstartedServer(inner)
	_ = srv.Listener.Close()
	srv.Listener = listener
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}
