package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"

	"github.com/connerdouglass/lmux/routing"
)

type ErrorResponse struct {
	Error APIError `json:"error"`
}

type APIError struct {
	Message string  `json:"message"`
	Type    string  `json:"type"`
	Param   *string `json:"param"`
	Code    string  `json:"code"`
}

func writeAPIError(
	w http.ResponseWriter,
	status int,
	apiError APIError,
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(ErrorResponse{
		Error: apiError,
	})
}

func writeInvocationError(
	w http.ResponseWriter,
	req *http.Request,
	err error,
) {
	// There is no point writing a response if the client
	// has already disconnected.
	if errors.Is(req.Context().Err(), context.Canceled) {
		return
	}

	status, apiError := classifyInvocationError(err)
	writeAPIError(w, status, apiError)
}

func classifyInvocationError(err error) (int, APIError) {
	leaves := leafErrors(err)

	counts := make(map[failureKind]int)

	for _, leaf := range leaves {
		counts[classifyFailure(leaf)]++
	}

	total := len(leaves)

	switch {
	case total == 0 || counts[failureInternal] > 0:
		return http.StatusInternalServerError, APIError{
			Message: "An internal server error occurred.",
			Type:    "server_error",
			Code:    "internal_error",
		}

	case counts[failureRateLimited] == total:
		return http.StatusTooManyRequests, APIError{
			Message: "All available models are rate limited.",
			Type:    "rate_limit_error",
			Code:    "rate_limit_exceeded",
		}

	case counts[failureTimeout] == total:
		return http.StatusGatewayTimeout, APIError{
			Message: "All available models timed out.",
			Type:    "server_error",
			Code:    "upstream_timeout",
		}

	case counts[failureUnavailable]+
		counts[failureRateLimited] == total:
		return http.StatusServiceUnavailable, APIError{
			Message: "No models are currently available. Please try again later.",
			Type:    "server_error",
			Code:    "model_unavailable",
		}

	default:
		return http.StatusBadGateway, APIError{
			Message: "All configured models failed to process the request.",
			Type:    "server_error",
			Code:    "upstream_failure",
		}
	}
}

type failureKind uint8

const (
	failureUnknown failureKind = iota
	failureUnavailable
	failureRateLimited
	failureTimeout
	failureUpstream
	failureInternal
)

func classifyFailure(err error) failureKind {
	switch {
	case errors.Is(err, routing.ErrNoModels),
		errors.Is(err, routing.ErrInvalidResponse):
		return failureInternal

	case errors.Is(err, routing.ErrUnhealthy),
		errors.Is(err, routing.ErrConcurrencyLimit),
		errors.Is(err, routing.ErrNotLoaded):
		return failureUnavailable

	case errors.Is(err, context.DeadlineExceeded):
		return failureTimeout
	}

	var upstreamErr *routing.UpstreamError

	if errors.As(err, &upstreamErr) {
		switch upstreamErr.StatusCode {
		case http.StatusTooManyRequests:
			return failureRateLimited

		case http.StatusRequestTimeout,
			http.StatusGatewayTimeout:
			return failureTimeout

		case http.StatusServiceUnavailable:
			return failureUnavailable

		default:
			return failureUpstream
		}
	}

	var netErr net.Error

	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return failureTimeout
		}

		return failureUpstream
	}

	return failureUnknown
}

func leafErrors(err error) []error {
	if err == nil {
		return nil
	}

	// Look through single-error wrappers for an aggregate.
	current := err

	for current != nil {
		switch wrapped := current.(type) {
		case interface{ Unwrap() []error }:
			var leaves []error

			for _, child := range wrapped.Unwrap() {
				leaves = append(leaves, leafErrors(child)...)
			}

			if len(leaves) == 0 {
				return []error{err}
			}

			return leaves

		case interface{ Unwrap() error }:
			current = wrapped.Unwrap()

		default:
			return []error{err}
		}
	}

	return []error{err}
}
