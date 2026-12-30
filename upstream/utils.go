package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func cloneRequest(
	ctx context.Context,
	req *http.Request,
) (*http.Request, error) {
	clone := req.Clone(ctx)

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

func rewriteModelBody(req *http.Request, modelName string) error {
	body, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	req.Body = http.NoBody

	if err != nil {
		return fmt.Errorf("read request body: %w", err)
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("decode JSON request: %w", err)
	}
	if payload == nil {
		return fmt.Errorf("expected JSON object")
	}

	modelJSON, err := json.Marshal(modelName)
	if err != nil {
		return fmt.Errorf("encode model name: %w", err)
	}

	payload["model"] = modelJSON

	rewritten, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode JSON request: %w", err)
	}

	// Ensure the rewritten request remains replayable.
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(rewritten)), nil
	}

	req.Body, err = req.GetBody()
	if err != nil {
		return err
	}

	// The new model identifier may have a different length.
	req.ContentLength = int64(len(rewritten))
	req.TransferEncoding = nil

	req.Header.Del("Content-Length")
	req.Header.Del("Transfer-Encoding")
	req.Header.Set("Content-Type", "application/json")

	return nil
}

func removeHopByHopHeaders(headers http.Header) {
	// Connection can nominate additional hop-by-hop headers.
	for _, value := range headers.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				headers.Del(name)
			}
		}
	}

	for _, name := range []string{
		"Connection",
		"Proxy-Connection",
		"Keep-Alive",
		"Proxy-Authenticate",
		"Proxy-Authorization",
		"TE",
		"Trailer",
		"Transfer-Encoding",
		"Upgrade",
	} {
		headers.Del(name)
	}
}

func joinURLPath(base, path string) string {
	return strings.TrimRight(base, "/") +
		"/" +
		strings.TrimLeft(path, "/")
}
