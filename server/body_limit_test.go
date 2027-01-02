package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/routing"
)

func TestChatCompletionsDefaultBodyLimitBoundary(t *testing.T) {
	const limit = 10 * 1024 * 1024

	tests := []struct {
		name        string
		bodySize    int
		wantStatus  int
		wantInvokes int32
	}{
		{
			name:        "exactly at limit is accepted",
			bodySize:    limit,
			wantStatus:  http.StatusOK,
			wantInvokes: 1,
		},
		{
			name:        "one byte over limit is rejected without invocation",
			bodySize:    limit + 1,
			wantStatus:  http.StatusRequestEntityTooLarge,
			wantInvokes: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &serveStub{label: "demo"}
			srv := &server{publicModels: map[string]routing.Model{"demo": model}}
			req := httptest.NewRequest(
				http.MethodPost,
				"/v1/chat/completions",
				strings.NewReader(chatCompletionBodyOfSize(t, tt.bodySize)),
			)
			rec := httptest.NewRecorder()

			srv.httpPostChatCompletions(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if got := model.invokes.Load(); got != tt.wantInvokes {
				t.Fatalf("model invocations = %d, want %d", got, tt.wantInvokes)
			}
		})
	}
}

func TestChatCompletionsConfiguredBodyLimit(t *testing.T) {
	const limit = 128

	for _, tt := range []struct {
		name        string
		bodySize    int
		wantStatus  int
		wantInvokes int32
	}{
		{name: "at configured limit", bodySize: limit, wantStatus: http.StatusOK, wantInvokes: 1},
		{name: "over configured limit", bodySize: limit + 1, wantStatus: http.StatusRequestEntityTooLarge, wantInvokes: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model := &serveStub{label: "demo"}
			srv := &server{
				publicModels: map[string]routing.Model{"demo": model},
				maxBodyBytes: limit,
			}
			req := httptest.NewRequest(
				http.MethodPost,
				"/v1/chat/completions",
				strings.NewReader(chatCompletionBodyOfSize(t, tt.bodySize)),
			)
			rec := httptest.NewRecorder()

			srv.httpPostChatCompletions(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if got := model.invokes.Load(); got != tt.wantInvokes {
				t.Fatalf("model invocations = %d, want %d", got, tt.wantInvokes)
			}
		})
	}
}

func TestNewConfiguresMaxBodyBytes(t *testing.T) {
	srv, err := New(context.Background(), nil, "", "", 123)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := srv.(*server)
	if !ok {
		t.Fatalf("server type = %T, want *server", srv)
	}
	if got.maxBodyBytes != 123 {
		t.Fatalf("max body bytes = %d, want 123", got.maxBodyBytes)
	}
}

func TestNewRejectsInvalidMaxBodyBytes(t *testing.T) {
	for _, limit := range []int64{0, -1} {
		if _, err := New(context.Background(), nil, "", "", limit); err == nil {
			t.Fatalf("New accepted max body bytes %d", limit)
		}
	}
}

type eofReadCloser struct {
	reads int
}

func (r *eofReadCloser) Read([]byte) (int, error) {
	r.reads++
	return 0, io.EOF
}

func (r *eofReadCloser) Close() error { return nil }

func TestChatCompletionsRejectsDeclaredOversizedBodyBeforeReading(t *testing.T) {
	const limit = 128
	model := &serveStub{label: "demo"}
	srv := &server{
		publicModels: map[string]routing.Model{"demo": model},
		maxBodyBytes: limit,
	}
	body := &eofReadCloser{}
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Body = body
	req.ContentLength = limit + 1
	rec := httptest.NewRecorder()

	srv.httpPostChatCompletions(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
	if body.reads != 0 {
		t.Fatalf("body read %d times, want no reads", body.reads)
	}
	if got := model.invokes.Load(); got != 0 {
		t.Fatalf("model invocations = %d, want 0", got)
	}
}

func TestChatCompletionsRejectsTrailingDataAfterJSON(t *testing.T) {
	for _, tt := range []struct {
		name        string
		body        string
		wantStatus  int
		wantInvokes int32
	}{
		{name: "trailing garbage", body: `{"model":"demo"} garbage`, wantStatus: http.StatusBadRequest, wantInvokes: 0},
		{name: "second JSON value", body: `{"model":"demo"} {"model":"demo"}`, wantStatus: http.StatusBadRequest, wantInvokes: 0},
		{name: "trailing whitespace", body: "{\"model\":\"demo\"} \n\t\r\n ", wantStatus: http.StatusOK, wantInvokes: 1},
		{name: "valid input", body: `{"model":"demo"}`, wantStatus: http.StatusOK, wantInvokes: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model := &serveStub{label: "demo"}
			srv := &server{
				publicModels: map[string]routing.Model{"demo": model},
				maxBodyBytes: 1024,
			}
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			srv.httpPostChatCompletions(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if got := model.invokes.Load(); got != tt.wantInvokes {
				t.Fatalf("model invocations = %d, want %d", got, tt.wantInvokes)
			}
		})
	}
}

func chatCompletionBodyOfSize(t *testing.T, size int) string {
	t.Helper()
	const prefix = `{"model":"demo","padding":"`
	const suffix = `"}`
	if size < len(prefix)+len(suffix) {
		t.Fatalf("requested body size %d is too small", size)
	}
	return prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
}
