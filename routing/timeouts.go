package routing

import (
	"context"
	"time"
)

const (
	// DefaultHealthCheckTimeout bounds each background health ping.
	DefaultHealthCheckTimeout = 5 * time.Second
)

var healthCheckTimeout = DefaultHealthCheckTimeout

func healthCheckContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, healthCheckTimeout)
}
