package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/compiler"
)

type urlCaptureTransport struct {
	lastURL *url.URL
}

func (t *urlCaptureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.lastURL = req.URL
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusOK)
	return rec.Result(), nil
}

func TestPingSendsConfiguredAPIKey(t *testing.T) {
	const wantKey = "secret-upstream-key"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/models/gpt-4o-mini" {
			http.NotFound(w, req)
			return
		}

		auth := req.Header.Get("Authorization")
		if auth != "Bearer "+wantKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "openai",
		BaseURL: server.URL + "/v1",
		APIKey:  wantKey,
	}, "gpt-4o-mini")
	if err != nil {
		t.Fatal(err)
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !healthy {
		t.Fatal("expected model to be healthy with correct API key")
	}
}

func TestPingUnhealthyWithoutOrWrongAPIKey(t *testing.T) {
	const wantKey = "secret-upstream-key"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		auth := req.Header.Get("Authorization")
		if auth != "Bearer "+wantKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	baseURL := server.URL + "/v1"

	withKey, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "openai",
		BaseURL: baseURL,
		APIKey:  "wrong-key",
	}, "gpt-4o-mini")
	if err != nil {
		t.Fatal(err)
	}

	healthy, err := withKey.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if healthy {
		t.Fatal("expected model to be unhealthy with wrong API key")
	}

	withoutKey, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "openai",
		BaseURL: baseURL,
	}, "gpt-4o-mini")
	if err != nil {
		t.Fatal(err)
	}

	healthy, err = withoutKey.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if healthy {
		t.Fatal("expected model to be unhealthy without API key")
	}
}

func TestPingKeylessUpstream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "" {
			http.Error(w, "unexpected authorization", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	model, err := NewOpenAIModel(compiler.UpstreamConfig{
		Name:    "local",
		BaseURL: server.URL + "/v1",
	}, "local-model")
	if err != nil {
		t.Fatal(err)
	}

	healthy, err := model.Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !healthy {
		t.Fatal("expected keyless upstream to be healthy")
	}
}

func TestPingURLConstruction(t *testing.T) {
	base, err := url.Parse("http://upstream.example/v1/")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		baseURL   *url.URL
		modelName string
		wantURL   string
	}{
		{
			name:      "trailing slash on base url",
			baseURL:   base,
			modelName: "gpt-4o-mini",
			wantURL:   "http://upstream.example/v1/models/gpt-4o-mini",
		},
		{
			name: "no trailing slash",
			baseURL: func() *url.URL {
				u := *base
				u.Path = "/v1"
				return &u
			}(),
			modelName: "gpt-4o-mini",
			wantURL:   "http://upstream.example/v1/models/gpt-4o-mini",
		},
		{
			name: "model with colon",
			baseURL: func() *url.URL {
				u := *base
				u.Path = "/v1"
				return &u
			}(),
			modelName: "provider:model-name",
			wantURL:   "http://upstream.example/v1/models/provider:model-name",
		},
		{
			name: "model with slash",
			baseURL: func() *url.URL {
				u := *base
				u.Path = "/v1"
				return &u
			}(),
			modelName: "org/nested-model",
			wantURL:   "http://upstream.example/v1/models/org%2Fnested-model",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transport := &urlCaptureTransport{}
			m := &openaiModel{
				upstream: compiler.UpstreamConfig{
					Name:    "test",
					BaseURL: tt.baseURL.String(),
				},
				modelName: tt.modelName,
				baseURL:   tt.baseURL,
				client:    &http.Client{Transport: transport},
			}

			_, err := m.Ping(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if transport.lastURL == nil {
				t.Fatal("expected ping request url to be captured")
			}
			if got := transport.lastURL.String(); got != tt.wantURL {
				t.Fatalf("expected url %q, got %q", tt.wantURL, got)
			}
		})
	}
}

func TestPingURLConstructionUsesConfiguredBaseURLString(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/models/test-model" {
			http.NotFound(w, req)
			return
		}
		if strings.Count(req.URL.Path, "//") > 0 {
			http.Error(w, "malformed path", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	for _, baseURL := range []string{server.URL + "/v1", server.URL + "/v1/"} {
		model, err := NewOpenAIModel(compiler.UpstreamConfig{
			Name:    "test",
			BaseURL: baseURL,
		}, "test-model")
		if err != nil {
			t.Fatal(err)
		}

		healthy, err := model.Ping(context.Background())
		if err != nil {
			t.Fatalf("baseURL %q: %v", baseURL, err)
		}
		if !healthy {
			t.Fatalf("baseURL %q: expected healthy ping", baseURL)
		}
	}
}
