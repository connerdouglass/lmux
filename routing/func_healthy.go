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
	"github.com/connerdouglass/lmux/metrics"
)

func Healthy(model Model, interval time.Duration) Model {
	return &healthyModel{
		model:    model,
		interval: interval,
	}
}

type healthyModel struct {
	model    Model
	interval time.Duration

	healthyMut sync.RWMutex
	healthy    bool
}

func (hm *healthyModel) Label() string {
	return hm.model.Label()
}

func (hm *healthyModel) InnerForMetrics() Model {
	return hm.model
}

func (hm *healthyModel) Startup(ctx context.Context) error {
	// Startup the model
	if err := hm.model.Startup(ctx); err != nil {
		return fmt.Errorf("startup model %q: %w", hm.model.Label(), err)
	}

	var interval time.Duration

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(interval):
				interval = hm.interval
			}

			pingCtx, cancel := healthCheckContext(ctx)
			newHealthy, err := hm.model.Ping(pingCtx)
			cancel()
			if err != nil {
				slog.Warn("health check failed",
					"interval", hm.interval,
					"error", err,
				)
			}

			hm.setHealthy(newHealthy)

			hm.healthyMut.RLock()
			currentHealthy := hm.healthy
			hm.healthyMut.RUnlock()

			if !currentHealthy {
				hm.setLoaded(false)
				continue
			}

			loadedCtx, loadedCancel := healthCheckContext(ctx)
			loaded, loadedErr := hm.model.Loaded(loadedCtx)
			loadedCancel()
			if loadedErr == nil {
				hm.setLoaded(loaded)
			}
		}
	}()

	return nil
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

	var metricValue float64
	if healthy {
		metricValue = 1
	}
	metrics.ModelHealthy.WithLabelValues(hm.model.Label()).Set(metricValue)

	if changed {
		slog.Info("health status changed",
			"healthy", healthy,
			"interval", hm.interval,
		)
	}
}

func (hm *healthyModel) setLoaded(loaded bool) {
	var metricValue float64
	if loaded {
		metricValue = 1
	}
	metrics.ModelLoaded.WithLabelValues(hm.model.Label()).Set(metricValue)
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
