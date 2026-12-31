package routing

import (
	"testing"

	"github.com/connerdouglass/lmux/metrics"
)

func TestAfterReleaseDoesNotDropGaugeForOtherLiveLimit(t *testing.T) {
	metrics.RegisterMetrics()
	metrics.LimitSources.ResetForTests()
	t.Cleanup(metrics.LimitSources.ResetForTests)

	registry := NewLimitRegistry()
	upstream, upModel := "mock", "chat"

	twoID := LimitIdentity{
		PublicModel:   "two",
		Path:          "0",
		Upstream:      upstream,
		UpstreamModel: upModel,
	}
	oneID := LimitIdentity{
		PublicModel:   "one",
		Path:          "0",
		Upstream:      upstream,
		UpstreamModel: upModel,
	}

	twoSlot := registry.StageCapacity(twoID, 1)
	registry.SetActiveLimits(map[LimitIdentity]struct{}{twoID: {}})

	twoSlot.inFlight.Add(1)
	notifyLimitSlot(twoSlot)

	if got := metrics.LimitInflightValue("two", upstream, upModel); got != 1 {
		t.Fatalf("two inflight = %v, want 1", got)
	}

	registry.SetActiveLimits(map[LimitIdentity]struct{}{oneID: {}})
	oneSlot := registry.StageCapacity(oneID, 1)
	oneSlot.inFlight.Add(1)
	notifyLimitSlot(oneSlot)

	if got := metrics.LimitInflightValue("one", upstream, upModel); got != 1 {
		t.Fatalf("one inflight = %v, want 1", got)
	}

	twoSlot.inFlight.Add(-1)
	notifyLimitSlot(twoSlot)
	registry.AfterRelease(twoID)

	if got := metrics.LimitInflightValue("two", upstream, upModel); got != 0 {
		t.Fatalf("two inflight after release = %v, want 0", got)
	}
	if got := metrics.LimitInflightValue("one", upstream, upModel); got != 1 {
		t.Fatalf("one inflight should remain while in flight, got %v", got)
	}
}
