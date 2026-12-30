package routing

import (
	"context"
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

func (hm *healthyModel) Startup(ctx context.Context) error {
	// Startup the model
	if err := hm.model.Startup(ctx); err != nil {
		return fmt.Errorf("startup model %q: %w", hm.model.Label(), err)
	}

	lastHealthy := hm.healthy

	var interval time.Duration

	go func() {
		for {
			select {
			case <-ctx.Done():
				fmt.Println("ctx done")
				return
			case <-time.After(interval):
				interval = hm.interval
			}

			// Ping the model
			newHealthy, err := hm.model.Ping(ctx)
			if err != nil {
				slog.Warn("health check failed",
					"interval", hm.interval,
					"error", err,
				)
			}

			// If the healthy value has changed, update it
			if newHealthy != lastHealthy {
				hm.healthyMut.Lock()
				hm.healthy = newHealthy
				hm.healthyMut.Unlock()
				lastHealthy = newHealthy

				slog.Info("health status changed",
					"healthy", newHealthy,
					"interval", hm.interval,
				)
			}

			// Update the metrics
			var metricValue float64
			if newHealthy {
				metricValue = 1
			} else {
				metricValue = 0
			}
			metrics.ModelHealthy.WithLabelValues(hm.model.Label()).Set(metricValue)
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
		return nil, ErrUnhealthy
	}
	return hm.model.Invoke(req)
}

func (hm *healthyModel) Ping(ctx context.Context) (bool, error) {
	hm.healthyMut.RLock()
	defer hm.healthyMut.RUnlock()
	return hm.healthy, nil
}

func (hm *healthyModel) Loaded(ctx context.Context) (bool, error) {
	return hm.model.Loaded(ctx)
}
