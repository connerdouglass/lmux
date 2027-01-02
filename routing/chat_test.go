package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type completionModel struct {
	body         []byte
	response     string
	responseBody io.ReadCloser
}

func (m *completionModel) Label() string { return "completion" }

func (m *completionModel) Startup(context.Context) error { return nil }

func (m *completionModel) Ping(context.Context) (bool, error) { return true, nil }

func (m *completionModel) Loaded(context.Context) (bool, error) { return true, nil }

func (m *completionModel) Invoke(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	m.body = body

	responseBody := m.responseBody
	if responseBody == nil {
		responseBody = io.NopCloser(strings.NewReader(m.response))
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       responseBody,
	}, nil
}

type countingReadCloser struct {
	reader *bytes.Reader
	read   int64
}

func (r *countingReadCloser) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.read += int64(n)
	return n, err
}

func (r *countingReadCloser) Close() error { return nil }

func TestChatCompleteBoundsResponseBody(t *testing.T) {
	const limit = 10 * 1024 * 1024
	body := &countingReadCloser{
		reader: bytes.NewReader(bytes.Repeat([]byte("x"), limit+2)),
	}
	model := &completionModel{responseBody: body}

	_, err := ChatComplete(context.Background(), model, []ChatMessage{
		TextMessage("user", "write a parser"),
	})
	if err == nil {
		t.Fatal("expected oversized response to fail")
	}
	if body.read > limit+1 {
		t.Fatalf("read %d response bytes, want at most %d", body.read, limit+1)
	}
}

func TestChatCompleteReturnsAssistantText(t *testing.T) {
	model := &completionModel{
		response: `{
			"choices": [
				{"message": {"role": "assistant", "content": "software development"}}
			]
		}`,
	}

	text, err := ChatComplete(context.Background(), model, []ChatMessage{
		TextMessage("user", "write a parser"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if text != "software development" {
		t.Fatalf("expected classifier text, got %q", text)
	}

	var payload struct {
		Stream   bool          `json:"stream"`
		Messages []ChatMessage `json:"messages"`
	}
	if err := json.Unmarshal(model.body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Stream {
		t.Fatal("classifier requests must disable streaming")
	}
	if len(payload.Messages) != 1 || payload.Messages[0].Role != "user" {
		t.Fatalf("unexpected messages: %#v", payload.Messages)
	}
}
