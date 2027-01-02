package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ChatMessage is one message in a chat completion request.
type ChatMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// TextMessage builds a chat message with plain-text content.
func TextMessage(role, content string) ChatMessage {
	encoded, _ := json.Marshal(content)
	return ChatMessage{
		Role:    role,
		Content: encoded,
	}
}

// ChatComplete invokes model with a non-streaming chat completion request
// and returns the assistant text from the first choice.
func ChatComplete(
	ctx context.Context,
	model Model,
	messages []ChatMessage,
) (string, error) {
	if model == nil {
		return "", fmt.Errorf("model is nil")
	}

	payload, err := json.Marshal(map[string]any{
		"model":    model.Label(),
		"messages": messages,
		"stream":   false,
	})
	if err != nil {
		return "", fmt.Errorf("encode chat completion request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"http://lmux.local/v1/chat/completions",
		bytes.NewReader(payload),
	)
	if err != nil {
		return "", fmt.Errorf("create chat completion request: %w", err)
	}

	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(payload)), nil
	}
	req.Body, err = req.GetBody()
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(len(payload))
	req.Header.Set("Content-Type", "application/json")

	res, err := model.Invoke(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()

	const maxResponseBodyBytes int64 = 10 * 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBodyBytes+1))
	if err != nil {
		return "", fmt.Errorf("read chat completion response: %w", err)
	}
	if int64(len(body)) > maxResponseBodyBytes {
		return "", fmt.Errorf("chat completion response body exceeds %d bytes", maxResponseBodyBytes)
	}

	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		return "", fmt.Errorf("expected JSON chat completion, got event stream")
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &completion); err != nil {
		return "", fmt.Errorf("decode chat completion response: %w", err)
	}
	if len(completion.Choices) == 0 {
		return "", fmt.Errorf("chat completion returned no choices")
	}

	text := strings.TrimSpace(messageText(completion.Choices[0].Message.Content))
	if text == "" {
		return "", fmt.Errorf("chat completion returned empty content")
	}

	return text, nil
}

func messageText(content json.RawMessage) string {
	if len(content) == 0 || string(content) == "null" {
		return ""
	}

	var text string
	if err := json.Unmarshal(content, &text); err == nil {
		return text
	}

	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(content, &parts); err == nil {
		var b strings.Builder
		for _, part := range parts {
			b.WriteString(part.Text)
		}
		return b.String()
	}

	return strings.TrimSpace(string(content))
}
