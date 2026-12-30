package routing

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/connerdouglass/lmux/logging"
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

func (hm *healthyModel) Startup(ctx context.Context) error {
	lastHealthy := hm.healthy

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(hm.interval):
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
		}
	}()
	return nil
}

func (hm *healthyModel) Invoke(req *http.Request) (*http.Response, error) {
	hm.healthyMut.Lock()
	healthy := hm.healthy
	hm.healthyMut.Unlock()

	if !healthy {
		logging.FromContext(req.Context()).Debug("skipping unhealthy model",
			"interval", hm.interval,
		)
		return nil, ErrUnhealthy
	}
	return hm.model.Invoke(req)
}

func (hm *healthyModel) Ping(ctx context.Context) (bool, error) {
	hm.healthyMut.Lock()
	defer hm.healthyMut.Unlock()
	return hm.healthy, nil
}
