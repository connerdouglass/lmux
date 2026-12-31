package server

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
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

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := &server{controlSocket: sock}
	done := make(chan error, 1)
	go func() { done <- srv.runControlServer(ctx, sock) }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected bind failure")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
	}
}
