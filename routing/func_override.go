package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

func Override(model Model, overrides map[string]any) Model {
	return &overrideModel{
		model:     model,
		overrides: overrides,
	}
}

type overrideModel struct {
	model     Model
	overrides map[string]any
}

func (om *overrideModel) Label() string {
	return om.model.Label()
}

func (om *overrideModel) routingChildModels() []Model {
	return []Model{om.model}
}

func (om *overrideModel) InnerForMetrics() Model {
	return om.model
}

func (om *overrideModel) Startup(ctx context.Context) error {
	return om.model.Startup(ctx)
}

func (om *overrideModel) Invoke(req *http.Request) (*http.Response, error) {
	outbound, err := overrideRequest(req, om.overrides)
	if err != nil {
		return nil, err
	}

	return om.model.Invoke(outbound)
}

func (om *overrideModel) Ping(ctx context.Context) (bool, error) {
	return om.model.Ping(ctx)
}

func (om *overrideModel) Loaded(ctx context.Context) (bool, error) {
	return om.model.Loaded(ctx)
}

func overrideRequest(
	req *http.Request,
	overrides map[string]any,
) (*http.Request, error) {
	clone, err := cloneReplayableRequest(req)
	if err != nil {
		return nil, err
	}

	if len(overrides) == 0 || clone.Body == nil || clone.Body == http.NoBody {
		return clone, nil
	}

	body, err := io.ReadAll(clone.Body)
	_ = clone.Body.Close()
	clone.Body = http.NoBody
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode JSON request: %w", err)
	}
	if payload == nil {
		return nil, fmt.Errorf("expected JSON object")
	}

	for key, value := range overrides {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("encode override %q: %w", key, err)
		}
		payload[key] = encoded
	}

	rewritten, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode JSON request: %w", err)
	}

	clone.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(rewritten)), nil
	}
	clone.Body, err = clone.GetBody()
	if err != nil {
		return nil, err
	}

	clone.ContentLength = int64(len(rewritten))
	clone.TransferEncoding = nil
	clone.Header.Del("Content-Length")
	clone.Header.Del("Transfer-Encoding")
	clone.Header.Set("Content-Type", "application/json")

	return clone, nil
}

func cloneReplayableRequest(req *http.Request) (*http.Request, error) {
	clone := req.Clone(req.Context())

	if req.Body == nil || req.Body == http.NoBody {
		return clone, nil
	}

	if req.GetBody == nil {
		return nil, errors.New("request body is not replayable")
	}

	body, err := req.GetBody()
	if err != nil {
		return nil, err
	}

	clone.Body = body
	return clone, nil
}
