package ssemetrics

import (
	"encoding/json"
	"strings"
)

// DataHasModelToken reports whether an OpenAI-style SSE data payload carries generated content.
func DataHasModelToken(data string) bool {
	if data == "" || data == "[DONE]" {
		return false
	}

	var payload struct {
		Choices []struct {
			Delta struct {
				Content          string          `json:"content"`
				Reasoning        string          `json:"reasoning"`
				ReasoningContent string          `json:"reasoning_content"`
				ToolCalls        json.RawMessage `json:"tool_calls"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &payload); err != nil {
		return false
	}

	for _, choice := range payload.Choices {
		delta := choice.Delta
		if strings.TrimSpace(delta.Content) != "" {
			return true
		}
		if strings.TrimSpace(delta.Reasoning) != "" {
			return true
		}
		if strings.TrimSpace(delta.ReasoningContent) != "" {
			return true
		}
		if len(delta.ToolCalls) > 0 && string(delta.ToolCalls) != "null" {
			return true
		}
	}
	return false
}
