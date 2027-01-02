package server

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRunReturnsListenerStartupError(t *testing.T) {
	tests := []struct {
		name             string
		apiListenerFails bool
	}{
		{name: "API listener", apiListenerFails: true},
		{name: "metrics listener"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			badListener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = badListener.Close() }()
			badAddr := badListener.Addr().String()

			goodListener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			goodAddr := goodListener.Addr().String()
			if err := goodListener.Close(); err != nil {
				t.Fatal(err)
			}

			s := &server{addr: goodAddr, metricsAddr: goodAddr}
			if tt.apiListenerFails {
				s.addr = badAddr
			} else {
				s.metricsAddr = badAddr
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			errCh := make(chan error, 1)
			go func() {
				errCh <- s.Run(ctx)
			}()

			select {
			case err := <-errCh:
				if err == nil {
					t.Fatal("Run returned nil after a listener startup error")
				}
				if !strings.Contains(err.Error(), badAddr) {
					t.Fatalf("Run error = %q, want listener address %q", err, badAddr)
				}
			case <-time.After(time.Second):
				cancel()
				select {
				case err := <-errCh:
					t.Fatalf("Run did not return promptly after a listener startup error (after cancellation, err = %v)", err)
				case <-time.After(time.Second):
					t.Fatal("Run did not return after a listener startup error or context cancellation")
				}
			}

			conn, err := net.DialTimeout("tcp", goodAddr, 100*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				t.Fatal("sibling server is still accepting connections")
			}
		})
	}
}
