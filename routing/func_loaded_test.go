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
	name    string
	loaded  bool
	invoked bool
}

func (m *loadStub) Label() string { return m.name }

func (m *loadStub) Startup(context.Context) error { return nil }

func (m *loadStub) Ping(context.Context) (bool, error) { return true, nil }

func (m *loadStub) Loaded(context.Context) (bool, error) { return m.loaded, nil }

func (m *loadStub) Invoke(*http.Request) (*http.Response, error) {
	m.invoked = true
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
