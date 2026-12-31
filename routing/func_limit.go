package routing

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/connerdouglass/lmux/metrics"
)

// Limit wraps model so at most max requests are in flight at once. When the
// limit is reached, Invoke returns ErrConcurrencyLimit immediately; parent
// combinators such as priority treat that as unavailable and move on.
//
// A slot is acquired at the start of Invoke and released when the response
// body is fully closed, including after streaming completes. Health checks,
// loaded probes, and startup do not acquire slots.
func Limit(model Model, max int) Model {
	if max < 1 {
		panic("limit: max must be positive")
	}
	return &limitModel{
		model: model,
		max:   int32(max),
	}
}

type limitModel struct {
	model    Model
	max      int32
	inFlight atomic.Int32

	metricSource *metrics.LimitSource

	startup sync.Once
}

func (lm *limitModel) routingChildModels() []Model {
	return []Model{lm.model}
}

func (lm *limitModel) Label() string {
	return lm.model.Label()
}

func (lm *limitModel) InnerForMetrics() Model {
	return lm.model
}

func (lm *limitModel) registerMetricSource(publicModel string, active bool) {
	if lm.metricSource != nil {
		lm.metricSource.SetActive(active)
		return
	}
	upstream, upstreamModel := UpstreamLabels(lm.model)
	src := &metrics.LimitSource{
		PublicModel:   publicModel,
		Upstream:      upstream,
		UpstreamModel: upstreamModel,
		InFlight:      &lm.inFlight,
		Max:           lm.max,
	}
	src.SetActive(active)
	lm.metricSource = src
	metrics.LimitSources.Register(src)
}

func (lm *limitModel) Startup(ctx context.Context) error {
	var err error
	lm.startup.Do(func() {
		err = lm.model.Startup(ctx)
	})
	return err
}

func (lm *limitModel) releaseInflightSlot() {
	lm.inFlight.Add(-1)
	if lm.metricSource != nil {
		metrics.LimitSources.NotifyInFlightChange(lm.metricSource)
	}
}

func (lm *limitModel) Invoke(req *http.Request) (*http.Response, error) {
	if !lm.tryAcquire() {
		RecordUpstreamAttempt(req, lm.model, ErrConcurrencyLimit)
		RecordLimitRejection(req, lm.model)
		return nil, ErrConcurrencyLimit
	}

	release := releaseOnce(func() {
		lm.releaseInflightSlot()
	})

	handOff := false
	defer func() {
		if !handOff {
			release()
		}
	}()

	res, err := lm.model.Invoke(req)
	if err != nil {
		return nil, err
	}

	if res == nil || res.Body == nil {
		return res, nil
	}

	handOff = true
	res.Body = ReleaseOnClose(res.Body, release)
	return res, nil
}

func (lm *limitModel) tryAcquire() bool {
	for {
		current := lm.inFlight.Load()
		if current >= lm.max {
			return false
		}
		if lm.inFlight.CompareAndSwap(current, current+1) {
			if lm.metricSource != nil {
				metrics.LimitSources.NotifyInFlightChange(lm.metricSource)
			}
			return true
		}
	}
}

func (lm *limitModel) Ping(ctx context.Context) (bool, error) {
	return lm.model.Ping(ctx)
}

func (lm *limitModel) Loaded(ctx context.Context) (bool, error) {
	return lm.model.Loaded(ctx)
}

// InFlight returns the number of active slots (for tests).
func (lm *limitModel) InFlight() int {
	return int(lm.inFlight.Load())
}
