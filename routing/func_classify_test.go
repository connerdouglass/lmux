package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type classifyStub struct {
	name     string
	reply    string
	err      error
	invoked  bool
	lastBody []byte
}

func (m *classifyStub) Label() string { return m.name }

func (m *classifyStub) Startup(context.Context) error { return nil }

func (m *classifyStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *classifyStub) Loaded(context.Context) (bool, error) { return true, nil }

func (m *classifyStub) Invoke(req *http.Request) (*http.Response, error) {
	m.invoked = true
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		m.lastBody, _ = io.ReadAll(body)
		_ = body.Close()
	}

	if m.err != nil {
		return nil, m.err
	}

	response := m.reply
	if response == "" {
		response = m.name
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(response)),
	}, nil
}

func classifierReply(label string) string {
	payload, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{
			{"message": map[string]string{"role": "assistant", "content": label}},
		},
	})
	return string(payload)
}

func classifyRequest(t *testing.T) *http.Request {
	t.Helper()

	payload := []byte(`{"model":"assistant","messages":[{"role":"user","content":"write a parser"}]}`)
	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(payload)), nil
	}
	req.Body, err = req.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestClassifyRoutesToMatchingRule(t *testing.T) {
	classifier := &classifyStub{name: "classifier", reply: classifierReply("software development")}
	admin := &classifyStub{name: "admin"}
	engineer := &classifyStub{name: "engineer"}

	req := classifyRequest(t)
	res, err := Classify(classifier, map[string]Model{
		"routine administrative tasks": admin,
		"software development":         engineer,
	}, nil).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "engineer" {
		t.Fatalf("expected engineer response, got %q", body)
	}
	if admin.invoked {
		t.Fatal("admin model should not have been invoked")
	}
	if !classifier.invoked || !engineer.invoked {
		t.Fatal("classifier and selected model should have been invoked")
	}
}

func TestClassifyUsesFallbackOnClassifierError(t *testing.T) {
	classifier := &classifyStub{name: "classifier", err: errors.New("classifier down")}
	engineer := &classifyStub{name: "engineer"}
	fallback := &classifyStub{name: "fallback"}

	res, err := Classify(classifier, map[string]Model{
		"software development": engineer,
	}, fallback).Invoke(classifyRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fallback" {
		t.Fatalf("expected fallback response, got %q", body)
	}
	if engineer.invoked {
		t.Fatal("rule model should not have been invoked")
	}
}

func TestClassifyUsesFallbackOnUnknownLabel(t *testing.T) {
	classifier := &classifyStub{name: "classifier", reply: classifierReply("something else")}
	engineer := &classifyStub{name: "engineer"}
	fallback := &classifyStub{name: "fallback"}

	res, err := Classify(classifier, map[string]Model{
		"software development": engineer,
	}, fallback).Invoke(classifyRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "fallback" {
		t.Fatalf("expected fallback response, got %q", body)
	}
}

func TestClassifyFailsWithoutFallback(t *testing.T) {
	classifier := &classifyStub{name: "classifier", err: errors.New("classifier down")}
	engineer := &classifyStub{name: "engineer"}

	_, err := Classify(classifier, map[string]Model{
		"software development": engineer,
	}, nil).Invoke(classifyRequest(t))
	if err == nil {
		t.Fatal("expected classifier error")
	}
}
