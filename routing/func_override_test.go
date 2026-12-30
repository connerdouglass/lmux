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

type captureModel struct {
	body []byte
}

func (m *captureModel) Label() string { return "capture" }

func (m *captureModel) Startup(context.Context) error { return nil }

func (m *captureModel) Ping(context.Context) (bool, error) { return true, nil }

func (m *captureModel) Loaded(context.Context) (bool, error) { return true, nil }

func (m *captureModel) Invoke(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	m.body = body

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{}`)),
	}, nil
}

func newJSONRequest(t *testing.T, payload string) *http.Request {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}

	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader([]byte(payload))), nil
	}
	req.Body, err = req.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(payload))
	return req
}

func TestOverrideRewritesRequestPayload(t *testing.T) {
	inner := &captureModel{}
	model := Override(inner, map[string]any{
		"temperature": 0.2,
		"max_tokens":  128.0,
		"stream":      false,
		"user":        "lmux",
		"metadata": map[string]any{
			"source": "override",
		},
	})

	original := `{"model":"assistant","temperature":0.9,"messages":[]}`
	req := newJSONRequest(t, original)

	res, err := model.Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	var payload map[string]any
	if err := json.Unmarshal(inner.body, &payload); err != nil {
		t.Fatal(err)
	}

	if payload["temperature"] != 0.2 {
		t.Fatalf("expected temperature 0.2, got %#v", payload["temperature"])
	}
	if payload["max_tokens"] != 128.0 {
		t.Fatalf("expected max_tokens 128, got %#v", payload["max_tokens"])
	}
	if payload["stream"] != false {
		t.Fatalf("expected stream false, got %#v", payload["stream"])
	}
	if payload["user"] != "lmux" {
		t.Fatalf("expected user lmux, got %#v", payload["user"])
	}
	if payload["model"] != "assistant" {
		t.Fatalf("expected original model to remain until upstream rewrite, got %#v", payload["model"])
	}

	metadata, ok := payload["metadata"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested metadata object, got %#v", payload["metadata"])
	}
	if metadata["source"] != "override" {
		t.Fatalf("expected nested source override, got %#v", metadata["source"])
	}

	replayed, err := req.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = replayed.Close() }()

	unchanged, err := io.ReadAll(replayed)
	if err != nil {
		t.Fatal(err)
	}
	if string(unchanged) != original {
		t.Fatalf("original request body was mutated: %s", unchanged)
	}
}
