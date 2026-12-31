package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ControlReloadPath is the HTTP path used on the unix control socket.
const ControlReloadPath = "/v1/reload"

// DefaultControlSocket returns the default unix control socket path.
func DefaultControlSocket() string {
	return defaultControlSocket()
}

func defaultControlSocket() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "lmux.sock")
	}
	return "/tmp/lmux.sock"
}

type socketIdentity struct {
	dev uint64
	ino uint64
}

func prepareControlSocket(path string) (string, error) {
	if path == "" {
		path = defaultControlSocket()
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil && !os.IsExist(err) {
		return "", fmt.Errorf("create control socket directory: %w", err)
	}

	if err := guardExistingControlSocket(path); err != nil {
		return "", err
	}

	return path, nil
}

func guardExistingControlSocket(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat control socket: %w", err)
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("control socket path %q exists and is not a unix socket", path)
	}

	conn, err := net.Dial("unix", path)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf(
			"control socket already in use by another lmux process; pass --control-socket",
		)
	}

	var opErr *net.OpError
	if errors.As(err, &opErr) && errors.Is(opErr.Err, syscall.ECONNREFUSED) {
		if remErr := os.Remove(path); remErr != nil && !errors.Is(remErr, os.ErrNotExist) {
			return fmt.Errorf("remove stale control socket: %w", remErr)
		}
		return nil
	}

	return fmt.Errorf("check control socket %q: %w", path, err)
}

func socketIdentityForPath(path string) (socketIdentity, error) {
	var id socketIdentity
	info, err := os.Stat(path)
	if err != nil {
		return id, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return id, fmt.Errorf("unsupported stat for %q", path)
	}
	id.dev = uint64(stat.Dev)
	id.ino = stat.Ino
	return id, nil
}

func (s *server) runControlServer(ctx context.Context, socketPath string) error {
	path, err := prepareControlSocket(socketPath)
	if err != nil {
		return err
	}

	listener, err := net.Listen("unix", path)
	if err != nil {
		return fmt.Errorf("listen control socket: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return fmt.Errorf("chmod control socket: %w", err)
	}

	identity, err := socketIdentityForPath(path)
	if err != nil {
		_ = listener.Close()
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+ControlReloadPath, s.handleControlReload)

	srv := http.Server{Handler: mux}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), controlShutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		_ = listener.Close()
		removeControlSocketIfOwned(path, identity)
	}()

	slog.Info("control socket listening", "path", path)

	err = srv.Serve(listener)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve control socket: %w", err)
	}
	return nil
}

func removeControlSocketIfOwned(path string, owned socketIdentity) {
	current, err := socketIdentityForPath(path)
	if err != nil {
		return
	}
	if current.dev == owned.dev && current.ino == owned.ino {
		_ = os.Remove(path)
	}
}

func (s *server) handleControlReload(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Config string `json:"config"`
	}
	if req.Body != nil {
		dec := json.NewDecoder(io.LimitReader(req.Body, 1<<20))
		if err := dec.Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeControlError(w, http.StatusBadRequest, fmt.Errorf("decode reload request: %w", err))
			return
		}
	}

	configPath := strings.TrimSpace(body.Config)
	result, err := s.Reload(req.Context(), configPath)
	if err != nil {
		writeControlError(w, http.StatusBadRequest, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func writeControlError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":    false,
		"error": err.Error(),
	})
}

const controlShutdownTimeout = 5 * time.Second
