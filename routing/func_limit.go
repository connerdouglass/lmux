package routing

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"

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

// Limit wraps model so at most max requests are in flight at once.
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
	if lm.registry != nil && lm.slot.Load() == nil {
		id := lm.identity
		if id.PublicModel == "" && id.Path == "" {
			upstream, upstreamModel := UpstreamLabels(model)
			id.Upstream = upstream
			id.UpstreamModel = upstreamModel
		}
		if s := lm.registry.StageCapacity(id, lm.max); s != nil {
			lm.slot.Store(s)
		}
	}
	return lm
}

type limitModel struct {
	model    Model
	max      int32
	registry *LimitRegistry
	identity LimitIdentity
	slot     atomic.Pointer[LimitSlot]

	inFlight     atomic.Int32
	metricSource *metrics.LimitSource

	startup  sync.Once
	slotInit sync.Once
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
	if lm.registry != nil {
		return
	}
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

func (lm *limitModel) ensureSlot() *LimitSlot {
	if s := lm.slot.Load(); s != nil {
		return s
	}
	if lm.registry == nil {
		return nil
	}
	lm.slotInit.Do(func() {
		if lm.slot.Load() != nil {
			return
		}
		lm.slot.Store(lm.registry.Slot(lm.identity))
	})
	return lm.slot.Load()
}

func (lm *limitModel) releaseInflight(slot *LimitSlot) {
	if slot != nil {
		slot.inFlight.Add(-1)
		notifyLimitSlot(slot)
		if lm.registry != nil {
			lm.registry.AfterRelease(lm.identity)
		}
		return
	}
	lm.inFlight.Add(-1)
	if lm.metricSource != nil {
		metrics.LimitSources.NotifySource(lm.metricSource)
	}
}

func (lm *limitModel) Invoke(req *http.Request) (*http.Response, error) {
	if !lm.tryAcquire() {
		RecordUpstreamAttempt(req, lm.model, ErrConcurrencyLimit)
		RecordLimitRejection(req, lm.model)
		return nil, ErrConcurrencyLimit
	}

	slot := lm.ensureSlot()
	release := releaseOnce(func() {
		lm.releaseInflight(slot)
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
	if slot := lm.ensureSlot(); slot != nil {
		for {
			current := slot.inFlight.Load()
			if current >= slot.Max() {
				return false
			}
			if slot.inFlight.CompareAndSwap(current, current+1) {
				notifyLimitSlot(slot)
				return true
			}
		}
	}
	for {
		current := lm.inFlight.Load()
		if current >= lm.max {
			return false
		}
		if lm.inFlight.CompareAndSwap(current, current+1) {
			if lm.metricSource != nil {
				metrics.LimitSources.NotifySource(lm.metricSource)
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
	if slot := lm.ensureSlot(); slot != nil {
		return int(slot.inFlight.Load())
	}
	return int(lm.inFlight.Load())
}

// LimitSlotForTests returns the first shared limit slot in a model tree (tests only).
func LimitSlotForTests(model Model) *LimitSlot {
	var slot *LimitSlot
	walkLimitModels(model, map[Model]struct{}{}, func(lm *limitModel) {
		if slot == nil {
			slot = lm.ensureSlot()
		}
	})
	return slot
}

func walkLimitModels(model Model, seen map[Model]struct{}, fn func(*limitModel)) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if lm, ok := model.(*limitModel); ok {
		fn(lm)
	}
	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			walkLimitModels(child, seen, fn)
		}
	}
}
