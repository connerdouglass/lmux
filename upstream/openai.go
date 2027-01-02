package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/internal/ssemetrics"
	"github.com/connerdouglass/lmux/logging"
	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

var upstreamClient = &http.Client{
	Transport: defaultUpstreamTransport(),
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// NewOpenAIModel creates a new model that follows the OpenAI API spec.
func NewOpenAIModel(upstream compiler.UpstreamConfig, modelName string) (routing.Model, error) {
	baseURL, err := url.Parse(upstream.BaseURL)
	if err != nil {
		return nil, err
	}

	return &openaiModel{
		upstream:  upstream,
		modelName: modelName,
		baseURL:   baseURL,
		client:    upstreamClient,
	}, nil
}

type openaiModel struct {
	upstream  compiler.UpstreamConfig
	modelName string
	baseURL   *url.URL
	client    *http.Client
}

func (m *openaiModel) Label() string {
	return m.modelName
}

// UpstreamMetricLabels implements routing upstream label resolution for metrics.
func (m *openaiModel) UpstreamMetricLabels() (string, string) {
	return m.upstream.Name, m.modelName
}

func (m *openaiModel) Startup(rootCtx context.Context) error {
	return nil
}

func (m *openaiModel) Loaded(ctx context.Context) (bool, error) {
	logger := logging.FromContext(ctx).With(
		"upstream", m.upstream.Name,
		"upstream_model", m.modelName,
	)

	psURL, err := ollamaProcessURL(m.upstream.BaseURL)
	if err != nil {
		return false, fmt.Errorf("build ollama process url: %w", err)
	}

	probeCtx, cancel := loadedProbeContext(ctx)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, psURL, nil)
	if err != nil {
		return false, fmt.Errorf("create request: %w", err)
	}
	if m.upstream.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+m.upstream.APIKey)
	}

	res, err := m.client.Do(req)
	if err != nil {
		logger.Debug("loaded check failed", "error", err)
		return false, fmt.Errorf("send request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	// Cloud providers and other non-Ollama upstreams do not expose
	// /api/ps. Treat those models as always loaded.
	if res.StatusCode == http.StatusNotFound {
		logger.Debug("upstream has no process list; treating model as loaded")
		return true, nil
	}

	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("ollama process list returned HTTP %d", res.StatusCode)
	}

	const maxProcessListBodyBytes int64 = 10 * 1024 * 1024
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxProcessListBodyBytes+1))
	if err != nil {
		return false, fmt.Errorf("read ollama process list: %w", err)
	}
	if int64(len(raw)) > maxProcessListBodyBytes {
		return false, fmt.Errorf("ollama process list response body exceeds %d bytes", maxProcessListBodyBytes)
	}

	var payload struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&payload); err != nil {
		return false, fmt.Errorf("decode ollama process list: %w", err)
	}

	for _, model := range payload.Models {
		if model.Name == m.modelName || model.Model == m.modelName {
			logger.Debug("model is loaded")
			return true, nil
		}
	}

	logger.Debug("model is not loaded")
	return false, nil
}

func ollamaProcessURL(baseURL string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}

	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/v1")
	u.Path = strings.TrimRight(path, "/") + "/api/ps"
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (m *openaiModel) Ping(ctx context.Context) (bool, error) {
	logger := logging.FromContext(ctx).With(
		"upstream", m.upstream.Name,
		"upstream_model", m.modelName,
	)

	pingURL := strings.TrimRight(m.upstream.BaseURL, "/") +
		"/models/" + url.PathEscape(m.modelName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pingURL, nil)
	if err != nil {
		return false, fmt.Errorf("create request: %w", err)
	}
	if m.upstream.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+m.upstream.APIKey)
	}
	res, err := m.client.Do(req)
	if err != nil {
		logger.Debug("upstream ping failed", "error", err)
		return false, fmt.Errorf("send request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	healthy := res.StatusCode == 200
	logger.Debug("upstream ping completed",
		"status", res.StatusCode,
		"healthy", healthy,
	)
	return healthy, nil
}

func (m *openaiModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context()).With(
		"upstream", m.upstream.Name,
		"upstream_model", m.modelName,
	)

	outbound, err := cloneRequest(req.Context(), req)
	if err != nil {
		return nil, err
	}

	if err := m.rewriteRequest(outbound); err != nil {
		if outbound.Body != nil {
			_ = outbound.Body.Close()
		}
		return nil, err
	}

	logger.Debug("forwarding request upstream", "url", outbound.URL.Redacted())

	sentAt := time.Now()
	res, err := m.client.Do(outbound)
	if err != nil {
		logger.Warn("upstream request failed", "error", err)
		invokeErr := fmt.Errorf(
			"%s[%s]: %w",
			m.upstream.Name,
			m.modelName,
			err,
		)
		routing.RecordUpstreamAttempt(req, m, invokeErr)
		return nil, invokeErr
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		logger.Warn("upstream returned error status", "status", res.StatusCode)
		invokeErr := m.responseError(res)
		routing.RecordUpstreamAttempt(req, m, invokeErr)
		return nil, invokeErr
	}

	logger.Debug("upstream request succeeded", "status", res.StatusCode)
	routing.RecordUpstreamAttempt(req, m, nil)
	res.Header.Set(metrics.ServingUpstreamHeader, m.upstream.Name)
	res.Body = wrapUpstreamStreamBody(res.Body, res.Header.Get("Content-Type"), sentAt, m.upstream.Name, m.modelName)
	return res, nil
}

func wrapUpstreamStreamBody(body io.ReadCloser, contentType string, sentAt time.Time, upstream, upstreamModel string) io.ReadCloser {
	if body == nil || !strings.HasPrefix(contentType, "text/event-stream") {
		return body
	}

	pr, pw := io.Pipe()
	go func() {
		defer func() { _ = body.Close() }()
		recorded := false
		err := ssemetrics.Forward(pw, body, func() {
			if recorded {
				return
			}
			recorded = true
			metrics.UpstreamTimeToFirstToken.WithLabelValues(upstream, upstreamModel).Observe(
				time.Since(sentAt).Seconds(),
			)
		})
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.Close()
	}()
	return pr
}

func (m *openaiModel) rewriteRequest(req *http.Request) error {
	// Rewrite the destination while preserving the request
	// path and query parameters.
	req.URL.Scheme = m.baseURL.Scheme
	req.URL.Host = m.baseURL.Host
	req.URL.Path = joinURLPath(m.baseURL.Path, strings.TrimPrefix(req.URL.Path, "/v1/"))
	req.URL.RawPath = ""

	// Host controls the outgoing HTTP Host header.
	req.Host = m.baseURL.Host

	// Incoming server requests have RequestURI populated.
	// It must be empty for outgoing client requests.
	req.RequestURI = ""

	// Remove headers that should not be forwarded.
	removeHopByHopHeaders(req.Header)

	// Never forward the caller's credentials upstream.
	req.Header.Del("Authorization")
	req.Header.Del("Cookie")

	if m.upstream.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+m.upstream.APIKey)
	}

	// Rewrite the model identifier in JSON request bodies.
	if req.Body != nil && req.Body != http.NoBody {
		if err := rewriteModelBody(req, m.modelName); err != nil {
			return fmt.Errorf("rewrite model body: %w", err)
		}
	}

	return nil
}

func (m *openaiModel) responseError(res *http.Response) error {
	defer func() { _ = res.Body.Close() }()

	const maxErrorBody = 64 * 1024

	body, err := io.ReadAll(
		io.LimitReader(res.Body, maxErrorBody+1),
	)

	truncated := len(body) > maxErrorBody
	if truncated {
		body = body[:maxErrorBody]
	}

	upstreamErr := &routing.UpstreamError{
		Upstream:   m.upstream.Name,
		Model:      m.modelName,
		StatusCode: res.StatusCode,
		Header:     res.Header.Clone(),
		Body:       body,
		Truncated:  truncated,
	}

	if err != nil {
		return errors.Join(
			upstreamErr,
			fmt.Errorf("read upstream error body: %w", err),
		)
	}

	return upstreamErr
}
