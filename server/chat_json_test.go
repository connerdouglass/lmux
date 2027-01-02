package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/connerdouglass/lmux/routing"
)

type trailingJSONStub struct {
	invoked atomic.Bool
}

func (m *trailingJSONStub) Label() string { return "demo" }

func (m *trailingJSONStub) Startup(context.Context) error { return nil }

func (m *trailingJSONStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *trailingJSONStub) Loaded(context.Context) (bool, error) {
	return true, nil
}

func (m *trailingJSONStub) Invoke(*http.Request) (*http.Response, error) {
	m.invoked.Store(true)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

func TestHTTPPostChatCompletionsRejectsTrailingJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "trailing garbage",
			body: `{"model":"demo","messages":[]} garbage`,
		},
		{
			name: "second JSON value",
			body: `{"model":"demo","messages":[]} {"model":"demo","messages":[]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &trailingJSONStub{}
			srv := &server{publicModels: map[string]routing.Model{"demo": model}}

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tt.body))
			srv.httpPostChatCompletions(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if model.invoked.Load() {
				t.Fatal("model was invoked for trailing data, want no invocation")
			}
		})
	}
}

func TestHTTPPostChatCompletionsAcceptsTrailingWhitespace(t *testing.T) {
	model := &trailingJSONStub{}
	srv := &server{publicModels: map[string]routing.Model{"demo": model}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost,
		"/v1/chat/completions",
		strings.NewReader("{\"model\":\"demo\",\"messages\":[]} \n\t\r\n  "),
	)
	srv.httpPostChatCompletions(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !model.invoked.Load() {
		t.Fatal("model was not invoked for valid request with trailing whitespace")
	}
}
