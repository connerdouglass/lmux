package routing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/connerdouglass/lmux/logging"
)

// HealthyOption configures optional healthy() behavior.
type HealthyOption func(*healthyModel)

// WithHealthRegistry seeds and records health across config generations.
func WithHealthRegistry(registry *HealthRegistry) HealthyOption {
	return func(hm *healthyModel) {
		hm.registry = registry
	}
}

func Healthy(model Model, interval time.Duration, opts ...HealthyOption) Model {
	hm := &healthyModel{
		model:    model,
		interval: interval,
	}
	for _, opt := range opts {
		opt(hm)
	}
	if hm.registry != nil {
		if seeded, ok := hm.registry.Seed(model); ok {
			hm.healthy = seeded
		}
	}
	return hm
}

type healthyModel struct {
	model    Model
	interval time.Duration
	registry *HealthRegistry

	healthyMut sync.RWMutex
	healthy    bool

	probeCancel context.CancelFunc
}

func (hm *healthyModel) routingChildModels() []Model {
	return []Model{hm.model}
}

func (hm *healthyModel) Label() string {
	return hm.model.Label()
}

func (hm *healthyModel) InnerForMetrics() Model {
	return hm.model
}

func (hm *healthyModel) Startup(rootCtx context.Context) error {
	if err := hm.model.Startup(rootCtx); err != nil {
		return fmt.Errorf("startup model %q: %w", hm.model.Label(), err)
	}

	pingCtx, cancel := context.WithTimeout(rootCtx, DefaultHealthCheckTimeout)
	newHealthy, err := hm.model.Ping(pingCtx)
	cancel()
	if err != nil {
		slog.Warn("initial health check failed",
			"interval", hm.interval,
			"error", err,
		)
	}
	hm.setHealthy(newHealthy)

	probeCtx, cancelProbes := context.WithCancel(rootCtx)
	hm.probeCancel = cancelProbes

	go func() {
		interval := hm.interval
		for {
			select {
			case <-probeCtx.Done():
				return
			case <-time.After(interval):
				interval = hm.interval
			}

			pingCtx, cancel := healthCheckContext(probeCtx)
			newHealthy, err := hm.model.Ping(pingCtx)
			cancel()
			if err != nil {
				slog.Warn("health check failed",
					"interval", hm.interval,
					"error", err,
				)
			}

			hm.setHealthy(newHealthy)
		}
	}()

	return nil
}

func (hm *healthyModel) shutdownNode(context.Context) {
	if hm.probeCancel != nil {
		hm.probeCancel()
	}
}

func (hm *healthyModel) Invoke(req *http.Request) (*http.Response, error) {
	hm.healthyMut.RLock()
	healthy := hm.healthy
	hm.healthyMut.RUnlock()

	if !healthy {
		logging.FromContext(req.Context()).Debug("skipping unhealthy model",
			"interval", hm.interval,
		)
		RecordUpstreamAttempt(req, hm.model, ErrUnhealthy)
		return nil, ErrUnhealthy
	}
	res, err := hm.model.Invoke(req)
	if err != nil && invokeIndicatesUnhealthy(req, err) {
		logging.FromContext(req.Context()).Warn("marking model unhealthy after invoke error",
			"error", err,
			"interval", hm.interval,
		)
		hm.setHealthy(false)
	}
	return res, err
}

func (hm *healthyModel) Ping(ctx context.Context) (bool, error) {
	hm.healthyMut.RLock()
	defer hm.healthyMut.RUnlock()
	return hm.healthy, nil
}

func (hm *healthyModel) Loaded(ctx context.Context) (bool, error) {
	hm.healthyMut.RLock()
	healthy := hm.healthy
	hm.healthyMut.RUnlock()
	if !healthy {
		return false, nil
	}
	return hm.model.Loaded(ctx)
}

func (hm *healthyModel) setHealthy(healthy bool) {
	hm.healthyMut.Lock()
	changed := hm.healthy != healthy
	hm.healthy = healthy
	hm.healthyMut.Unlock()

	SetModelHealthyGauge(hm.model, healthy)
	if hm.registry != nil {
		hm.registry.Record(hm.model, healthy)
	}

	if changed {
		slog.Info("health status changed",
			"healthy", healthy,
			"interval", hm.interval,
		)
	}
}

func invokeIndicatesUnhealthy(req *http.Request, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(req.Context().Err(), context.Canceled) {
		return false
	}

	if errors.Is(err, ErrConcurrencyLimit) {
		return false
	}

	var upstreamErr *UpstreamError
	if errors.As(err, &upstreamErr) {
		return upstreamErr.Retryable()
	}

	return true
}
