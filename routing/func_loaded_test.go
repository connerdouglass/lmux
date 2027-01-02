package routing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type loadStub struct {
	name      string
	loaded    bool
	invoked   bool
	invokeErr error
}

func (m *loadStub) Label() string { return m.name }

func (m *loadStub) Startup(context.Context) error { return nil }

func (m *loadStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *loadStub) Loaded(context.Context) (bool, error) { return m.loaded, nil }

func (m *loadStub) Invoke(*http.Request) (*http.Response, error) {
	m.invoked = true
	if m.invokeErr != nil {
		return nil, m.invokeErr
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(m.name)),
	}, nil
}

func TestLoadedSelectsFirstLoadedModel(t *testing.T) {
	unloaded := &loadStub{name: "cold", loaded: false}
	loaded := &loadStub{name: "warm", loaded: true}
	later := &loadStub{name: "later", loaded: true}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Loaded(unloaded, loaded, later).Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "warm" {
		t.Fatalf("expected first loaded model, got %q", body)
	}
	if unloaded.invoked || later.invoked {
		t.Fatal("only the first loaded model should be invoked")
	}
}

func TestLoadedInvokesLaterModelAfterInvokeError(t *testing.T) {
	first := &loadStub{name: "first", loaded: true, invokeErr: errors.New("first invoke failed")}
	second := &loadStub{name: "second", loaded: true}
	later := &loadStub{name: "later", loaded: true}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := Loaded(first, second, later).Invoke(req)
	if err != nil {
		t.Fatalf("expected later loaded model to succeed after invoke error, got %v", err)
	}
	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "second" {
		t.Fatalf("expected second model response, got %q", body)
	}
	if !first.invoked || !second.invoked || later.invoked {
		t.Fatal("expected first two loaded models to be invoked and later to remain uninvoked")
	}
}

func TestLoadedAggregatesInvokeErrorsWhenAllCandidatesFail(t *testing.T) {
	firstErr := errors.New("first invoke failed")
	secondErr := errors.New("second invoke failed")
	first := &loadStub{name: "first", loaded: true, invokeErr: firstErr}
	second := &loadStub{name: "second", loaded: true, invokeErr: secondErr}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Loaded(first, second).Invoke(req)
	if errors.Is(err, ErrNotLoaded) {
		t.Fatalf("expected invoke errors without ErrNotLoaded, got %v", err)
	}
	if !errors.Is(err, firstErr) || !errors.Is(err, secondErr) {
		t.Fatalf("expected both invoke errors, got %v", err)
	}
	if !first.invoked || !second.invoked {
		t.Fatal("expected all loaded models to be invoked")
	}
}

func TestLoadedAttributesFinalErrorToLastInvokedModel(t *testing.T) {
	firstErr := errors.New("first invoke failed")
	secondErr := errors.New("second invoke failed")
	first := &loadStub{name: "first", loaded: true, invokeErr: firstErr}
	unloaded := &loadStub{name: "unloaded", loaded: false}
	second := &loadStub{name: "second", loaded: true, invokeErr: secondErr}
	lastUnloaded := &loadStub{name: "last-unloaded", loaded: false}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Loaded(first, unloaded, second, lastUnloaded).Invoke(req)
	if !errors.Is(err, firstErr) || !errors.Is(err, secondErr) {
		t.Fatalf("expected both invoke errors, got %v", err)
	}

	candidate := metricCandidateFromError(err, nil)
	if candidate != second {
		if candidate == nil {
			t.Fatalf("expected final error attributed to %q, got no candidate", second.Label())
		}
		t.Fatalf("expected final error attributed to %q, got %q", second.Label(), candidate.Label())
	}
}

func TestLoadedFailsWhenNoneLoaded(t *testing.T) {
	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Loaded(
		&loadStub{name: "a", loaded: false},
		&loadStub{name: "b", loaded: false},
	).Invoke(req)
	if !errors.Is(err, ErrNotLoaded) {
		t.Fatalf("expected ErrNotLoaded, got %v", err)
	}
}
