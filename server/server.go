package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/connerdouglass/lmux/internal/ssemetrics"
	"github.com/connerdouglass/lmux/logging"
	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

type Server interface {
	Run(ctx context.Context) error
}

func New(
	ctx context.Context,
	publicModels map[string]routing.Model,
	addr string,
	metricsAddr string,
	maxBodyBytes ...int64,
) (Server, error) {
	bodyLimit := defaultMaxBodyBytes
	if len(maxBodyBytes) > 0 {
		bodyLimit = maxBodyBytes[0]
		if bodyLimit <= 0 {
			return nil, fmt.Errorf("max body bytes must be greater than zero")
		}
	}
	srv := &server{
		publicModels: publicModels,
		addr:         addr,
		metricsAddr:  metricsAddr,
		maxBodyBytes: bodyLimit,
	}
	if err := srv.initialize(ctx); err != nil {
		return nil, fmt.Errorf("initialize server: %w", err)
	}
	return srv, nil
}

type server struct {
	publicModels map[string]routing.Model
	addr         string
	metricsAddr  string
	maxBodyBytes int64
}

func (s *server) initialize(ctx context.Context) error {
	metrics.RegisterMetrics()

	for label, model := range s.publicModels {
		if err := model.Startup(ctx); err != nil {
			return fmt.Errorf("startup model '%s': %w", label, err)
		}
	}

	return nil
}

func (s *server) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Go(func() {
		errCh <- s.runOpenAIServer(ctx, s.addr)
	})
	wg.Go(func() {
		errCh <- s.runPrometheusServer(ctx, s.metricsAddr)
	})

	err := <-errCh
	if err != nil {
		cancel()
	}
	wg.Wait()
	if err != nil {
		return err
	}
	return <-errCh
}

func (s *server) runOpenAIServer(ctx context.Context, addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", s.httpGetModels)
	mux.HandleFunc("GET /models", s.httpGetModels)
	mux.HandleFunc("GET /v1/models/{model}", s.httpGetModel)
	mux.HandleFunc("GET /models/{model}", s.httpGetModel)
	mux.HandleFunc("POST /v1/chat/completions", s.httpPostChatCompletions)
	mux.HandleFunc("POST /chat/completions", s.httpPostChatCompletions)

	srv := http.Server{
		Addr:    addr,
		Handler: s.logRequests(mux),
	}

	go func() {
		<-ctx.Done()
		slog.Info("shutting down server")
		if err := srv.Close(); err != nil {
			slog.Error("listener close failed", "error", err)
		}
	}()

	slog.Info("server listening", "addr", addr)

	err := srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen error: %w", err)
	}
	return nil
}

func (s *server) httpGetModels(w http.ResponseWriter, req *http.Request) {
	response := ModelsResponse{
		Object: "list",
		Data:   []ModelsResponse_Model{},
	}
	for label := range s.publicModels {
		response.Data = append(response.Data, ModelsResponse_Model{
			ID:     label,
			Object: "model",
		})
	}
	w.Header().Add("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response)
}

func (s *server) httpGetModel(w http.ResponseWriter, req *http.Request) {
	label := req.PathValue("model")
	req = req.WithContext(logging.With(req.Context(), "model", label))

	if _, ok := s.publicModels[label]; !ok {
		logging.FromContext(req.Context()).Warn("model not found")
		writeAPIError(w, http.StatusNotFound, APIError{
			Message: fmt.Sprintf("model not found: '%s'", label),
		})
		return
	}

	response := ModelsResponse_Model{
		ID:     label,
		Object: "model",
	}
	w.Header().Add("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(response)
}

func (s *server) httpPostChatCompletions(w http.ResponseWriter, req *http.Request) {
	// Read the whole request body
	maxBodyBytes := s.maxBodyBytes
	if maxBodyBytes <= 0 {
		maxBodyBytes = defaultMaxBodyBytes
	}
	var body requestWithModel
	var err error
	if req.ContentLength > maxBodyBytes {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		err = errBodyTooLarge
	} else {
		body, err = readBodyAndModelWithLimit(req.Body, maxBodyBytes)
	}
	if err != nil {
		if errors.Is(err, errBodyTooLarge) {
			logging.FromContext(req.Context()).Warn("chat completion request body too large",
				"error", err,
			)
			recordRejectedChatRequest(metrics.UnknownPublicModel, http.StatusRequestEntityTooLarge)
			writeAPIError(w, http.StatusRequestEntityTooLarge, APIError{
				Message: "Request body too large.",
				Type:    "invalid_request_error",
				Code:    "body_too_large",
			})
			return
		}
		logging.FromContext(req.Context()).Warn("invalid chat completion request",
			"error", err,
		)
		recordRejectedChatRequest(metrics.UnknownPublicModel, http.StatusBadRequest)
		writeAPIError(w, http.StatusBadRequest, APIError{
			Message: "Invalid request body.",
			Type:    "invalid_request_error",
			Code:    "invalid_body",
		})
		return
	}

	req = req.WithContext(logging.With(req.Context(), "model", body.model))

	// See if the model exists
	model, ok := s.publicModels[body.model]
	if !ok {
		logging.FromContext(req.Context()).Warn("model not found")
		recordRejectedChatRequest(metrics.UnknownPublicModel, http.StatusNotFound)
		writeAPIError(w, http.StatusNotFound, APIError{
			Message: fmt.Sprintf("model not found: '%s'", body.model),
		})
		return
	}

	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body.rawMessage)), nil
	}
	req.Body, _ = req.GetBody()
	req.ContentLength = int64(len(body.rawMessage))
	req = req.WithContext(metrics.WithPublicModel(req.Context(), body.model))
	serveModel(w, req, model)
}

func (s *server) runPrometheusServer(ctx context.Context, addr string) error {
	// Create the HTTP mux
	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())

	// Create the HTTP server
	server := http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// Close the server when the context is cancelled
	go func() {
		<-ctx.Done()
		if err := server.Close(); err != nil {
			slog.Error("prometheus server close failed", "error", err)
		}
	}()

	// Run the server
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen and serve prometheus server: %w", err)
	}
	return nil
}

func (s *server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		ctx := logging.With(req.Context(),
			"method", req.Method,
			"path", req.URL.Path,
		)
		req = req.WithContext(ctx)

		next.ServeHTTP(recorder, req)

		level := slog.LevelInfo
		switch {
		case recorder.status >= 500:
			level = slog.LevelError
		case recorder.status >= 400:
			level = slog.LevelWarn
		}

		logging.FromContext(req.Context()).Log(req.Context(), level, "request completed",
			"status", recorder.status,
			"duration", time.Since(start),
			"bytes", recorder.bytes,
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
	wrote  bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wrote {
		return
	}
	r.wrote = true
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(p []byte) (int, error) {
	if !r.wrote {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

const defaultMaxBodyBytes int64 = 10 * 1024 * 1024

var errBodyTooLarge = errors.New("request body too large")

func readBodyAndModel(body io.ReadCloser) (requestWithModel, error) {
	return readBodyAndModelWithLimit(body, defaultMaxBodyBytes)
}

func readBodyAndModelWithLimit(body io.ReadCloser, maxBytes int64) (requestWithModel, error) {
	defer func() { _ = body.Close() }()
	var result requestWithModel
	raw, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return result, err
	}
	if int64(len(raw)) > maxBytes {
		return result, errBodyTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&result); err != nil {
		return result, err
	}
	// Only whitespace may follow the first JSON value.
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return result, errors.New("trailing data after JSON value")
		}
		return result, err
	}
	return result, nil
}

type requestWithModel struct {
	model      string
	rawMessage json.RawMessage
}

func (r *requestWithModel) MarshalJSON() ([]byte, error) {
	return r.rawMessage, nil
}

func (r *requestWithModel) UnmarshalJSON(raw []byte) error {
	r.rawMessage = raw
	var jsonModel struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(raw, &jsonModel); err != nil {
		return err
	}
	r.model = jsonModel.Model
	return nil
}

// hopByHopResponseHeaders returns the canonical header names that must not be
// forwarded to the client: the standard hop-by-hop set plus any header
// nominated by a Connection header value.
func hopByHopResponseHeaders(header http.Header) map[string]bool {
	drop := make(map[string]bool)
	for _, value := range header.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			if name = strings.TrimSpace(name); name != "" {
				drop[http.CanonicalHeaderKey(name)] = true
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
		drop[http.CanonicalHeaderKey(name)] = true
	}
	return drop
}

func serveModel(
	w http.ResponseWriter,
	req *http.Request,
	model routing.Model,
) {
	logger := logging.FromContext(req.Context())
	logger.Debug("routing chat completion")

	publicModel := metrics.PublicModelFromContext(req.Context())
	metrics.InflightRequests.WithLabelValues(publicModel).Inc()
	start := time.Now()
	var finalStatus int

	defer func() {
		metrics.InflightRequests.WithLabelValues(publicModel).Dec()
		if finalStatus == 0 {
			finalStatus = http.StatusOK
		}
		metrics.RequestsTotal.WithLabelValues(
			publicModel,
			metrics.RequestStatusLabel(finalStatus),
		).Inc()
		metrics.RequestDuration.WithLabelValues(publicModel).Observe(time.Since(start).Seconds())
	}()

	writer := &responseLifecycle{
		ResponseWriter: w,
		publicModel:    publicModel,
		requestStart:   start,
	}

	var resp *http.Response
	defer func() {
		var panicValue any

		if resp != nil && resp.Body != nil {
			func() {
				defer func() {
					if p := recover(); p != nil {
						panicValue = p
					}
				}()
				_ = resp.Body.Close()
			}()
		}

		if p := recover(); p != nil {
			panicValue = p
		}

		if panicValue == nil {
			return
		}

		if isAbortPanic(panicValue) {
			panic(http.ErrAbortHandler)
		}

		logger.Error("panic serving chat completion",
			"panic", panicValue,
			"stack", string(debug.Stack()),
		)

		if writer.headersSent {
			panic(http.ErrAbortHandler)
		}

		finalStatus = http.StatusInternalServerError
		writeAPIError(writer, http.StatusInternalServerError, APIError{
			Message: "An internal server error occurred.",
			Type:    "server_error",
			Code:    "internal_error",
		})
	}()

	resp, err := model.Invoke(req)
	if err != nil {
		status, apiError := classifyInvocationError(err)
		finalStatus = status
		logger.Log(req.Context(), requestErrorLevel(status), "chat completion failed",
			"status", status,
			"code", apiError.Code,
			"error", err,
		)
		writeInvocationError(writer, req, err)
		return
	}

	// Filter hop-by-hop headers, including headers nominated by Connection,
	// mirroring upstream.removeHopByHopHeaders. The internal serving-upstream
	// header is captured for metrics but not forwarded.
	hopByHop := hopByHopResponseHeaders(resp.Header)
	for key, values := range resp.Header {
		if http.CanonicalHeaderKey(key) == metrics.ServingUpstreamHeader {
			if writer.servingUpstream == "" && len(values) > 0 {
				writer.servingUpstream = values[0]
			}
			continue
		}
		if hopByHop[http.CanonicalHeaderKey(key)] {
			continue
		}
		for _, value := range values {
			writer.Header().Add(key, value)
		}
	}

	writer.WriteHeader(resp.StatusCode)
	finalStatus = resp.StatusCode

	if strings.HasPrefix(
		resp.Header.Get("Content-Type"),
		"text/event-stream",
	) {
		if err := streamResponse(writer, resp.Body, writer.markFirstToken); err != nil {
			logger.Warn("stream interrupted", "error", err)
		}
		return
	}

	if _, err := io.Copy(writer, resp.Body); err != nil {
		logger.Warn("response copy interrupted", "error", err)
	}
}

// responseLifecycle tracks whether response headers were committed so panics
// after streaming has started do not send a second HTTP response.
type responseLifecycle struct {
	http.ResponseWriter
	headersSent      bool
	publicModel      string
	servingUpstream  string
	requestStart     time.Time
	firstTokenMarked bool
}

func (w *responseLifecycle) WriteHeader(status int) {
	w.headersSent = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseLifecycle) Write(p []byte) (int, error) {
	if !w.headersSent {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *responseLifecycle) markFirstToken() {
	if w.firstTokenMarked || w.requestStart.IsZero() {
		return
	}
	w.firstTokenMarked = true
	upstream := w.servingUpstream
	if upstream == "" {
		upstream = "unknown"
	}
	metrics.TimeToFirstToken.WithLabelValues(w.publicModel, upstream).Observe(
		time.Since(w.requestStart).Seconds(),
	)
}

func (w *responseLifecycle) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseLifecycle) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func isAbortPanic(p any) bool {
	if p == http.ErrAbortHandler {
		return true
	}
	err, ok := p.(error)
	return ok && errors.Is(err, http.ErrAbortHandler)
}

func requestErrorLevel(status int) slog.Level {
	if status >= 500 {
		return slog.LevelError
	}
	return slog.LevelWarn
}

func streamResponse(
	w http.ResponseWriter,
	body io.Reader,
	onToken func(),
) error {
	controller := http.NewResponseController(w)
	flusher := &flushWriter{ResponseWriter: w, controller: controller}
	return ssemetrics.Forward(flusher, body, onToken)
}

type flushWriter struct {
	http.ResponseWriter
	controller *http.ResponseController
}

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.ResponseWriter.Write(p)
	if err == nil {
		_ = f.controller.Flush()
	}
	return n, err
}
