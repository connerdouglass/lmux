package server

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/connerdouglass/lmux/routing"
)

func TestPrepareControlSocketRejectsLiveSocket(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lmux.sock")

	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	err = guardExistingControlSocket(path)
	if err == nil {
		t.Fatal("expected error when socket is in use")
	}
}

func TestPrepareControlSocketRemovesStaleSocket(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lmux.sock")

	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()

	if err := guardExistingControlSocket(path); err != nil {
		t.Fatalf("expected stale socket removal: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expected stale socket path removed")
	}
}

func TestControlSocketRemovedOnlyWhenOwned(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lmux.sock")

	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if ul, ok := listener.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	owned, err := socketIdentityForPath(path)
	if err != nil {
		t.Fatal(err)
	}

	wrong := socketIdentity{dev: owned.dev, ino: owned.ino + 1}
	removeControlSocketIfOwned(path, wrong)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("socket should remain when ownership does not match")
	}

	_ = listener.Close()
	removeControlSocketIfOwned(path, owned)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expected owned socket to be removed on shutdown")
	}
}

func TestSecondServerFailsWhenSocketInUse(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "lmux.sock")

	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	_, _, _, err = listenControlSocket(sock)
	if err == nil {
		t.Fatal("expected bind failure")
	}
}

func TestRunFailsBeforeOpenAIWhenControlSocketInUse(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "lmux.sock")
	busy, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()

	ctx := context.Background()
	srv, err := NewWithOptions(ctx, Options{
		PublicModels:  map[string]routing.Model{},
		Addr:          "127.0.0.1:0",
		MetricsAddr:   "127.0.0.1:0",
		ControlSocket: sock,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := srv.Run(ctx); err == nil {
		t.Fatal("expected Run to fail when control socket is in use")
	}
}

func TestControlShutdownPreservesReplacedSocket(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lmux.sock")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := &server{}
	socketPath, listener, identity, err := listenControlSocket(path)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		_ = srv.runControlServer(ctx, socketPath, listener, identity)
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := net.Dial("unix", path); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("control server did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}

	_ = os.Remove(path)
	replacement, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = replacement.Close() }()

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("control server shutdown timed out")
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatal("replacement socket path should still exist after shutdown")
	}
	if conn, err := net.Dial("unix", path); err != nil {
		t.Fatalf("replacement socket should still accept connections: %v", err)
	} else {
		_ = conn.Close()
	}
}
