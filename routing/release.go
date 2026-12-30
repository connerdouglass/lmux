package routing

import (
	"io"
	"log/slog"
	"runtime/debug"
	"sync"
)

// CloseBody closes a response body and recovers from panics so goroutines
// cannot take down the process.
func CloseBody(body io.ReadCloser) {
	if body == nil {
		return
	}
	defer func() {
		if p := recover(); p != nil {
			slog.Error("panic closing response body",
				"panic", p,
				"stack", string(debug.Stack()),
			)
		}
	}()
	_ = body.Close()
}

// ReleaseOnClose wraps a response body so release runs exactly once, when
// the body is closed (or immediately if body is nil).
func ReleaseOnClose(body io.ReadCloser, release func()) io.ReadCloser {
	if release == nil {
		return body
	}
	if body == nil {
		release()
		return nil
	}
	return &releaseOnClose{
		ReadCloser: body,
		release:    release,
	}
}

type releaseOnClose struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (r *releaseOnClose) Close() (err error) {
	r.once.Do(func() {
		if r.release != nil {
			defer r.release()
		}
		if r.ReadCloser != nil {
			err = r.ReadCloser.Close()
		}
	})
	return err
}

// releaseOnce returns a function that runs fn at most once.
func releaseOnce(fn func()) func() {
	var once sync.Once
	return func() {
		once.Do(fn)
	}
}
