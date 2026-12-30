package routing

import (
	"io"
	"sync"
)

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

func (r *releaseOnClose) Close() error {
	var err error
	r.once.Do(func() {
		if r.ReadCloser != nil {
			err = r.ReadCloser.Close()
		}
		if r.release != nil {
			r.release()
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
