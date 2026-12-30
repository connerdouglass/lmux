package upstream

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
