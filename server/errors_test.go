package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/connerdouglass/lmux/routing"
)

func TestClassifyInvocationError(t *testing.T) {
	upstream := func(status int) error {
		return &routing.UpstreamError{
			StatusCode: status,
		}
	}

	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{
			name: "all rate limited",
			err: errors.Join(
				upstream(429),
				upstream(429),
			),
			status: http.StatusTooManyRequests,
			code:   "rate_limit_exceeded",
		},
		{
			name: "all unavailable",
			err: errors.Join(
				routing.ErrUnhealthy,
				routing.ErrConcurrencyLimit,
				upstream(503),
			),
			status: http.StatusServiceUnavailable,
			code:   "model_unavailable",
		},
		{
			name: "all timed out",
			err: errors.Join(
				context.DeadlineExceeded,
				upstream(504),
			),
			status: http.StatusGatewayTimeout,
			code:   "upstream_timeout",
		},
		{
			name: "mixed failures",
			err: errors.Join(
				upstream(429),
				upstream(500),
				context.DeadlineExceeded,
			),
			status: http.StatusBadGateway,
			code:   "upstream_failure",
		},
		{
			name:   "upstream authentication failure",
			err:    upstream(401),
			status: http.StatusBadGateway,
			code:   "upstream_failure",
		},
		{
			name: "internal failure",
			err: errors.Join(
				routing.ErrInvalidResponse,
				upstream(503),
			),
			status: http.StatusInternalServerError,
			code:   "internal_error",
		},
		{
			name: "nested wrapped aggregate",
			err: fmt.Errorf("priority: %w", errors.Join(
				fmt.Errorf("random: %w", errors.Join(
					upstream(429),
					upstream(429),
				)),
				upstream(429),
			)),
			status: http.StatusTooManyRequests,
			code:   "rate_limit_exceeded",
		},
		{
			name:   "unknown failure",
			err:    errors.New("unexpected error"),
			status: http.StatusBadGateway,
			code:   "upstream_failure",
		},
		{
			name:   "nil error",
			err:    nil,
			status: http.StatusInternalServerError,
			code:   "internal_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, apiErr := classifyInvocationError(tt.err)

			if status != tt.status {
				t.Errorf(
					"status = %d, want %d",
					status, tt.status,
				)
			}

			if apiErr.Code != tt.code {
				t.Errorf(
					"code = %q, want %q",
					apiErr.Code, tt.code,
				)
			}
		})
	}
}
