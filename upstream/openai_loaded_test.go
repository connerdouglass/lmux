package upstream

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/compiler"
)

func TestOllamaProcessURLTrimsV1(t *testing.T) {
	got, err := ollamaProcessURL("http://localhost:11434/v1")
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://localhost:11434/api/ps" {
		t.Fatalf("expected trimmed process URL, got %q", got)
	}
}

func TestLoadedUsesOllamaProcessList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api/ps" {
			http.NotFound(w, req)
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"models": []map[string]string{
				{"name": "inkling-2-mini:latest", "model": "inkling-2-mini:latest"},
			},
		})
	}))
	defer server.Close()

	loadedModel, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "inkling-2-mini:latest")
	if err != nil {
		t.Fatal(err)
	}

	unloadedModel, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "ollama",
		BaseURL: server.URL + "/v1",
	}, "ornith:9b")
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := loadedModel.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !loaded {
		t.Fatal("expected listed model to be loaded")
	}

	loaded, err = unloadedModel.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if loaded {
		t.Fatal("expected missing model to be unloaded")
	}
}

type loadedRoundTripFunc func(*http.Request) (*http.Response, error)

func (f loadedRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type loadedCountingBody struct {
	reader *strings.Reader
	read   int64
}

func (b *loadedCountingBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += int64(n)
	return n, err
}

func (b *loadedCountingBody) Close() error { return nil }

func TestLoadedBoundsProcessListResponse(t *testing.T) {
	const limit = 10 * 1024 * 1024
	const prefix = `{"models":[{"name":"`
	const suffix = `"}]}`
	payload := prefix + strings.Repeat("x", limit+2-len(prefix)-len(suffix)) + suffix
	body := &loadedCountingBody{reader: strings.NewReader(payload)}
	model := &openaiModel{
		upstream: compiler.UpstreamConfig{
			Name:    "ollama",
			BaseURL: "http://upstream.example/v1",
		},
		modelName: "model",
		client: &http.Client{Transport: loadedRoundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       body,
			}, nil
		})},
	}

	_, err := model.Loaded(context.Background())
	if err == nil {
		t.Fatal("expected oversized process list response to fail")
	}
	if body.read > limit+1 {
		t.Fatalf("read %d response bytes, want at most %d", body.read, limit+1)
	}
}

func TestLoadedTreatsMissingProcessListAsLoaded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.NotFound(w, req)
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "openai",
		BaseURL: server.URL + "/v1",
	}, "gpt-6-luna")
	if err != nil {
		t.Fatal(err)
	}

	loaded, err := model.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !loaded {
		t.Fatal("expected non-Ollama upstream to be treated as loaded")
	}
}
