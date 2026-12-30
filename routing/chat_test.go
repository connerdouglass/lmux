package routing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type completionModel struct {
	body     []byte
	response string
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

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(m.response)),
	}, nil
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
