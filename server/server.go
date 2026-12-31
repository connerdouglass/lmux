package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/internal/ssemetrics"
	"github.com/connerdouglass/lmux/logging"
	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

type Server interface {
	Run(ctx context.Context) error
	Reload(ctx context.Context, configPath string) (*ReloadResult, error)
	ConfigPath() string
	SetConfigPath(path string)
}

// Options configures a reload-capable lmux server.
type Options struct {
	PublicModels   map[string]routing.Model
	Addr           string
	MetricsAddr    string
	ControlSocket  string
	ConfigPath     string
	Compiler       *compiler.Compiler
	ConfigHash     string
	OpenAIListener net.Listener
}

func New(
	ctx context.Context,
	publicModels map[string]routing.Model,
	addr string,
	metricsAddr string,
) (Server, error) {
	return NewWithOptions(ctx, Options{
		PublicModels: publicModels,
		Addr:         addr,
		MetricsAddr:  metricsAddr,
	})
}

func NewWithOptions(ctx context.Context, opts Options) (Server, error) {
	srv := &server{
		addr:           opts.Addr,
		metricsAddr:    opts.MetricsAddr,
		controlSocket:  opts.ControlSocket,
		compiler:       opts.Compiler,
		openAIListener: opts.OpenAIListener,
	}
	if opts.ConfigPath != "" {
		srv.configPath.Store(opts.ConfigPath)
	}

	metrics.RegisterMetrics()

	number := generationCounter.Add(1)
	gen, err := newGraphGeneration(ctx, number, opts.ConfigHash, opts.PublicModels)
	if err != nil {
		return nil, fmt.Errorf("initialize server: %w", err)
	}
	srv.current.Store(gen)
	routing.RegisterLimitSources(opts.PublicModels)
	setConfigGenerationGauge(number, opts.ConfigHash)

	return srv, nil
}

type server struct {
	addr           string
	metricsAddr    string
	controlSocket  string
	openAIListener net.Listener
	compiler       *compiler.Compiler
	configPath     atomic.Value

	current  atomic.Pointer[graphGeneration]
	reloadMu sync.Mutex
}

func (s *server) currentGeneration() *graphGeneration {
	return s.current.Load()
}

func (s *server) withGeneration(fn func(*graphGeneration)) {
	gen := s.currentGeneration()
	if gen == nil {
		return
	}
	gen.acquire()
	defer gen.release()
	fn(gen)
}

func (s *server) Run(ctx context.Context) error {
	var controlPath string
	var controlListener net.Listener
	var controlIdentity socketIdentity
	if s.controlSocket != "" || s.compiler != nil {
		socket := s.controlSocket
		if socket == "" {
			socket = defaultControlSocket()
		}
		path, listener, identity, err := listenControlSocket(socket)
		if err != nil {
			return err
		}
		controlPath = path
		controlListener = listener
		controlIdentity = identity
	}

	var wg sync.WaitGroup
	wg.Go(func() {
		if err := s.runOpenAIServer(ctx, s.addr); err != nil {
			slog.Error("run openai server", "error", err)
		}
	})
	wg.Go(func() {
		if err := s.runPrometheusServer(ctx, s.metricsAddr); err != nil {
			slog.Error("run prometheus server", "error", err)
		}
	})
	if controlListener != nil {
		wg.Go(func() {
			if err := s.runControlServer(ctx, controlPath, controlListener, controlIdentity); err != nil {
				slog.Error("run control server", "error", err)
			}
		})
	}
	wg.Wait()
	return nil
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

	listener := s.openAIListener
	if listener == nil {
		var err error
		listener, err = net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("listen error: %w", err)
		}
	}

	slog.Info("server listening", "addr", listener.Addr().String())

	err := srv.Serve(listener)
	if !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen error: %w", err)
	}
	return nil
}

func (s *server) httpGetModels(w http.ResponseWriter, req *http.Request) {
	s.withGeneration(func(gen *graphGeneration) {
		response := ModelsResponse{
			Object: "list",
			Data:   []ModelsResponse_Model{},
		}
		for label := range gen.publicModels {
			response.Data = append(response.Data, ModelsResponse_Model{
				ID:     label,
				Object: "model",
			})
		}
		w.Header().Add("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(response)
	})
}

func (s *server) httpGetModel(w http.ResponseWriter, req *http.Request) {
	label := req.PathValue("model")
	req = req.WithContext(logging.With(req.Context(), "model", label))

	s.withGeneration(func(gen *graphGeneration) {
		if _, ok := gen.publicModels[label]; !ok {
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
	})
}

func (s *server) httpPostChatCompletions(w http.ResponseWriter, req *http.Request) {
	body, err := readBodyAndModel(req.Body)
	if err != nil {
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

	gen := s.currentGeneration()
	if gen == nil {
		writeAPIError(w, http.StatusServiceUnavailable, APIError{
			Message: "Server is not ready.",
		})
		return
	}

	gen.acquire()
	defer gen.release()

	model, ok := gen.publicModels[body.model]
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
	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())

	server := http.Server{
		Addr:    addr,
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		if err := server.Close(); err != nil {
			slog.Error("prometheus server close failed", "error", err)
		}
	}()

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

func readBodyAndModel(body io.ReadCloser) (requestWithModel, error) {
	defer func() { _ = body.Close() }()
	var result requestWithModel
	err := json.NewDecoder(body).Decode(&result)
	return result, err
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

	for key, values := range resp.Header {
		if http.CanonicalHeaderKey(key) == metrics.ServingUpstreamHeader {
			if writer.servingUpstream == "" && len(values) > 0 {
				writer.servingUpstream = values[0]
			}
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
