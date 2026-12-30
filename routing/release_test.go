package routing

import (
	"io"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReleaseOnCloseRunsOnce(t *testing.T) {
	var count atomic.Int32
	release := func() {
		count.Add(1)
	}

	body := ReleaseOnClose(io.NopCloser(strings.NewReader("ok")), release)
	if err := body.Close(); err != nil {
		t.Fatal(err)
	}
	if err := body.Close(); err != nil {
		t.Fatal(err)
	}

	if count.Load() != 1 {
		t.Fatalf("release count = %d, want 1", count.Load())
	}
}

func TestReleaseOnCloseNilBody(t *testing.T) {
	var count atomic.Int32
	_ = ReleaseOnClose(nil, func() { count.Add(1) })

	if count.Load() != 1 {
		t.Fatalf("release count = %d, want 1", count.Load())
	}
}
