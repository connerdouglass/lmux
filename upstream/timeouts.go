package upstream

import (
	"context"
	"time"
)

const (
	// DefaultUpstreamDialTimeout bounds TCP connect time for upstream HTTP calls.
	// Generation and streaming are not capped by the HTTP client timeout.
	DefaultUpstreamDialTimeout = 3 * time.Second

	// DefaultLoadedProbeTimeout bounds loaded checks during request routing.
	DefaultLoadedProbeTimeout = 5 * time.Second
)

var (
	upstreamDialTimeout = DefaultUpstreamDialTimeout
	loadedProbeTimeout  = DefaultLoadedProbeTimeout
)

func loadedProbeContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, loadedProbeTimeout)
}
