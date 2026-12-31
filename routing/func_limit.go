package routing

import (
	"context"
	"net/http"
	"sync"

	"github.com/connerdouglass/lmux/metrics"
)

// LimitOption configures optional limit() behavior.
type LimitOption func(*limitModel)

// WithLimitRegistry shares in-flight slots across config generations.
func WithLimitRegistry(registry *LimitRegistry) LimitOption {
	return func(lm *limitModel) {
		lm.registry = registry
	}
}

// WithLimitIdentity binds this wrapper to a stable limit() expression identity.
func WithLimitIdentity(id LimitIdentity) LimitOption {
	return func(lm *limitModel) {
		lm.identity = id
	}
}

// Limit wraps model so at most max requests are in flight at once. When the
// limit is reached, Invoke returns ErrConcurrencyLimit immediately; parent
// combinators such as priority treat that as unavailable and move on.
//
// A slot is acquired at the start of Invoke and released when the response
// body is fully closed, including after streaming completes. Health checks,
// loaded probes, and startup do not acquire slots.
func Limit(model Model, max int, opts ...LimitOption) Model {
	if max < 1 {
		panic("limit: max must be positive")
	}
	lm := &limitModel{
		model: model,
		max:   int32(max),
	}
	for _, opt := range opts {
		opt(lm)
	}
	if lm.slot == nil {
		if lm.registry != nil {
			id := lm.identity
			if id.PublicModel == "" && id.Path == "" {
				upstream, upstreamModel := UpstreamLabels(model)
				id.Upstream = upstream
				id.UpstreamModel = upstreamModel
			}
			lm.slot = lm.registry.StageCapacity(id, lm.max)
		} else {
			slot := &LimitSlot{}
			slot.max.Store(lm.max)
			lm.slot = slot
		}
	}
	return lm
}

type limitModel struct {
	model    Model
	max      int32
	registry *LimitRegistry
	identity LimitIdentity
	slot     *LimitSlot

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

func (lm *limitModel) Startup(ctx context.Context) error {
	var err error
	lm.startup.Do(func() {
		if slot := lm.ensureSlot(); slot != nil {
			upstream, upstreamModel := UpstreamLabels(lm.model)
			metrics.LimitCapacity.WithLabelValues(upstream, upstreamModel).Set(float64(slot.Max()))
		}
		err = lm.model.Startup(ctx)
	})
	return err
}

func (lm *limitModel) ensureSlot() *LimitSlot {
	if lm.slot != nil {
		return lm.slot
	}
	if lm.registry == nil {
		return nil
	}
	lm.slot = lm.registry.Slot(lm.identity)
	return lm.slot
}

func (lm *limitModel) syncInflightGauge(slot *LimitSlot) {
	if slot == nil {
		return
	}
	upstream, upstreamModel := UpstreamLabels(lm.model)
	metrics.LimitInflight.WithLabelValues(upstream, upstreamModel).
		Set(float64(slot.inFlight.Load()))
}

func (lm *limitModel) Invoke(req *http.Request) (*http.Response, error) {
	if !lm.tryAcquire() {
		RecordUpstreamAttempt(req, lm.model, ErrConcurrencyLimit)
		RecordLimitRejection(req, lm.model)
		return nil, ErrConcurrencyLimit
	}

	slot := lm.ensureSlot()
	release := releaseOnce(func() {
		if slot == nil {
			return
		}
		slot.inFlight.Add(-1)
		lm.syncInflightGauge(slot)
		if lm.registry != nil {
			lm.registry.AfterRelease(lm.identity)
		}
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
	slot := lm.ensureSlot()
	if slot == nil {
		return false
	}
	for {
		current := slot.inFlight.Load()
		if current >= slot.Max() {
			return false
		}
		if slot.inFlight.CompareAndSwap(current, current+1) {
			lm.syncInflightGauge(slot)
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
	slot := lm.ensureSlot()
	if slot == nil {
		return 0
	}
	return int(slot.inFlight.Load())
}

// LimitSlotForTests returns the shared slot for a limit() wrapper (tests only).
func LimitSlotForTests(model Model) *LimitSlot {
	lm, ok := model.(*limitModel)
	if !ok || lm.slot == nil {
		return nil
	}
	return lm.slot
}
