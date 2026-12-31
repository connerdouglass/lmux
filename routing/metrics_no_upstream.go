package routing

import (
	"context"
	"errors"
	"net/http"
)

// MetricsNoUpstream labels failovers and upstream metrics when a multi-candidate
// combinator exhausts its candidates without a concrete upstream invoke result
// (for example loaded() with no loaded model).
const MetricsNoUpstream = "_none"

type metricsNoUpstream struct{}

func (metricsNoUpstream) Label() string { return MetricsNoUpstream }

func (metricsNoUpstream) UpstreamMetricLabels() (string, string) {
	return MetricsNoUpstream, MetricsNoUpstream
}

func (metricsNoUpstream) Startup(context.Context) error { return nil }

func (metricsNoUpstream) Ping(context.Context) (bool, error) { return false, nil }

func (metricsNoUpstream) Loaded(context.Context) (bool, error) { return false, nil }

func (metricsNoUpstream) Invoke(*http.Request) (*http.Response, error) {
	return nil, errors.New("routing: metrics-only sentinel upstream")
}

// MetricsNoUpstreamModel is the candidate wrapper for ErrNotLoaded-style failures.
var MetricsNoUpstreamModel Model = metricsNoUpstream{}
