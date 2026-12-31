package metrics

import (
	"sync"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
)

// LimitSource is a live limit() wrapper counted at scrape time.
type LimitSource struct {
	PublicModel    string
	Upstream       string
	UpstreamModel  string
	InFlight       *atomic.Int32
	Max            int32
	MaxAtomic      *atomic.Int32
	active         atomic.Bool
	unregistered   atomic.Bool
	onZeroCallback func(*LimitSource)
}

// SetActive marks whether this source contributes to lmux_limit_capacity.
func (s *LimitSource) SetActive(active bool) {
	if s == nil {
		return
	}
	s.active.Store(active)
}

// InFlightValue returns the current in-flight count.
func (s *LimitSource) InFlightValue() int32 {
	if s == nil || s.InFlight == nil {
		return 0
	}
	return s.InFlight.Load()
}

// Active reports whether capacity from this source should be exported.
func (s *LimitSource) Active() bool {
	if s == nil {
		return false
	}
	return s.active.Load()
}

type limitKey struct {
	model         string
	upstream      string
	upstreamModel string
}

// LimitMetricsRegistry tracks live limit wrappers for the collector.
type LimitMetricsRegistry struct {
	mu      sync.RWMutex
	sources map[*LimitSource]struct{}
}

func newLimitMetricsRegistry() *LimitMetricsRegistry {
	return &LimitMetricsRegistry{
		sources: make(map[*LimitSource]struct{}),
	}
}

// ResetForTests removes all registered sources (tests only).
func (r *LimitMetricsRegistry) ResetForTests() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.sources = make(map[*LimitSource]struct{})
	r.mu.Unlock()
}

// Register adds a limit source. When in-flight drops to zero after Unregister,
// the source is removed from the registry.
func (r *LimitMetricsRegistry) Register(src *LimitSource) {
	if r == nil || src == nil {
		return
	}
	src.onZeroCallback = r.tryRemove
	r.mu.Lock()
	r.sources[src] = struct{}{}
	r.mu.Unlock()
}

// Unregister stops capacity export and removes the source once in-flight is zero.
func (r *LimitMetricsRegistry) Unregister(src *LimitSource) {
	if r == nil || src == nil {
		return
	}
	src.unregistered.Store(true)
	src.active.Store(false)
	r.tryRemove(src)
}

func (r *LimitMetricsRegistry) tryRemove(src *LimitSource) {
	if r == nil || src == nil {
		return
	}
	if !src.unregistered.Load() {
		return
	}
	if src.InFlightValue() > 0 {
		return
	}
	r.mu.Lock()
	delete(r.sources, src)
	r.mu.Unlock()
}

// NotifySource is called when a source's in-flight count changes.
func (r *LimitMetricsRegistry) NotifySource(src *LimitSource) {
	r.tryRemove(src)
}

func (r *LimitMetricsRegistry) snapshot() (inflight map[limitKey]float64, capacity map[limitKey]float64) {
	inflight = make(map[limitKey]float64)
	capacity = make(map[limitKey]float64)

	r.mu.RLock()
	defer r.mu.RUnlock()

	for src := range r.sources {
		key := limitKey{
			model:         src.PublicModel,
			upstream:      src.Upstream,
			upstreamModel: src.UpstreamModel,
		}
		if n := float64(src.InFlightValue()); n > 0 {
			inflight[key] += n
		}
		max := src.Max
		if src.MaxAtomic != nil {
			max = src.MaxAtomic.Load()
		}
		if src.Active() && max > 0 {
			capacity[key] += float64(max)
		}
	}
	return inflight, capacity
}

// LimitMetricsCollector exports lmux_limit_inflight and lmux_limit_capacity.
type LimitMetricsCollector struct {
	registry *LimitMetricsRegistry

	inflightDesc *prometheus.Desc
	capacityDesc *prometheus.Desc
}

func newLimitMetricsCollector(registry *LimitMetricsRegistry) *LimitMetricsCollector {
	return &LimitMetricsCollector{
		registry: registry,
		inflightDesc: prometheus.NewDesc(
			"lmux_limit_inflight",
			"In-flight requests inside limit() wrappers, summed across active and draining generations.",
			[]string{"model", "upstream", "upstream_model"},
			nil,
		),
		capacityDesc: prometheus.NewDesc(
			"lmux_limit_capacity",
			"Configured concurrency capacity for limit() wrappers on the active generation.",
			[]string{"model", "upstream", "upstream_model"},
			nil,
		),
	}
}

func (c *LimitMetricsCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.inflightDesc
	ch <- c.capacityDesc
}

func (c *LimitMetricsCollector) Collect(ch chan<- prometheus.Metric) {
	inflight, capacity := c.registry.snapshot()

	seen := make(map[limitKey]struct{}, len(inflight)+len(capacity))
	for key := range inflight {
		seen[key] = struct{}{}
	}
	for key := range capacity {
		seen[key] = struct{}{}
	}

	for key := range seen {
		labels := []string{key.model, key.upstream, key.upstreamModel}
		ch <- prometheus.MustNewConstMetric(
			c.inflightDesc,
			prometheus.GaugeValue,
			inflight[key],
			labels...,
		)
		ch <- prometheus.MustNewConstMetric(
			c.capacityDesc,
			prometheus.GaugeValue,
			capacity[key],
			labels...,
		)
	}
}
