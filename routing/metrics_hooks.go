package routing

import (
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/connerdouglass/lmux/metrics"
)

// RecordUpstreamAttempt increments lmux_upstream_requests_total for one candidate try.
func RecordUpstreamAttempt(req *http.Request, candidate Model, err error) {
	publicModel := metrics.PublicModelFromContext(req.Context())
	upstream, upstreamModel := UpstreamLabels(metricCandidateFromError(err, candidate))
	outcome := classifyUpstreamOutcome(req, err)

	metrics.UpstreamRequestsTotal.WithLabelValues(
		publicModel,
		upstream,
		upstreamModel,
		outcome,
	).Inc()
}

// RecordFailover increments lmux_failovers_total when routing moves past a candidate.
func RecordFailover(req *http.Request, candidate Model, err error) {
	publicModel := metrics.PublicModelFromContext(req.Context())
	upstream, _ := UpstreamLabels(metricCandidateFromError(err, candidate))
	reason := classifyFailoverReason(req, err)
	metrics.FailoversTotal.WithLabelValues(publicModel, upstream, reason).Inc()
}

// RecordLimitRejection increments rejections when limit() has no capacity.
func RecordLimitRejection(req *http.Request, candidate Model) {
	publicModel := metrics.PublicModelFromContext(req.Context())
	upstream, upstreamModel := UpstreamLabels(candidate)
	metrics.LimitRejectionsTotal.WithLabelValues(publicModel, upstream, upstreamModel).Inc()
}

// modelProbeMetricLabels returns bounded upstream and label values for health/loaded gauges.
func modelProbeMetricLabels(model Model) (upstream, label string) {
	upstream, _ = UpstreamLabels(model)
	return upstream, model.Label()
}

// SetModelHealthyGauge records the result of a healthy() probe for one candidate model.
func SetModelHealthyGauge(model Model, healthy bool) {
	var value float64
	if healthy {
		value = 1
	}
	upstream, label := modelProbeMetricLabels(model)
	metrics.ModelHealthy.WithLabelValues(upstream, label).Set(value)
}

// SetModelLoadedGauge records the result of a loaded() probe for one candidate model.
func SetModelLoadedGauge(model Model, loaded bool) {
	var value float64
	if loaded {
		value = 1
	}
	upstream, label := modelProbeMetricLabels(model)
	metrics.ModelLoaded.WithLabelValues(upstream, label).Set(value)
}

func classifyFailoverReason(req *http.Request, err error) string {
	if errors.Is(err, ErrConcurrencyLimit) {
		return metrics.OutcomeLimit
	}
	return classifyUpstreamOutcome(req, err)
}

func classifyUpstreamOutcome(req *http.Request, err error) string {
	if err == nil {
		return metrics.OutcomeSuccess
	}

	switch {
	case errors.Is(err, ErrUnhealthy),
		errors.Is(err, ErrNotLoaded):
		return metrics.OutcomeUnavailable

	case errors.Is(err, ErrConcurrencyLimit):
		return metrics.OutcomeUnavailable

	case errors.Is(err, context.DeadlineExceeded):
		return metrics.OutcomeTimeout
	}

	if errors.Is(err, context.Canceled) ||
		errors.Is(req.Context().Err(), context.Canceled) {
		return metrics.OutcomeError
	}

	var upstreamErr *UpstreamError
	if errors.As(err, &upstreamErr) {
		switch upstreamErr.StatusCode {
		case http.StatusTooManyRequests:
			return metrics.OutcomeRateLimited
		case http.StatusRequestTimeout, http.StatusGatewayTimeout:
			return metrics.OutcomeTimeout
		case http.StatusServiceUnavailable:
			return metrics.OutcomeUnavailable
		default:
			return metrics.OutcomeError
		}
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return metrics.OutcomeTimeout
	}

	return metrics.OutcomeError
}
