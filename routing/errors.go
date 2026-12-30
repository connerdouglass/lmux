package routing

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	ErrUnhealthy        = errors.New("model is unhealthy")
	ErrConcurrencyLimit = errors.New("model concurrency limit reached")
	ErrNoModels         = errors.New("no models configured")
	ErrInvalidResponse  = errors.New("invalid model response")
	ErrNotLoaded        = errors.New("no loaded models")
)

type UpstreamError struct {
	Upstream   string
	Model      string
	StatusCode int
	Header     http.Header
	Body       []byte
	Truncated  bool
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf(
		"%s[%s]: upstream returned HTTP %d - %s",
		e.Upstream,
		e.Model,
		e.StatusCode,
		string(e.Body),
	)
}

func (e *UpstreamError) Retryable() bool {
	switch e.StatusCode {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests:
		return true
	default:
		return e.StatusCode >= 500
	}
}
