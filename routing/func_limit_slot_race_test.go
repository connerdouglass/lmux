package routing

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

func TestLimitEnsureSlotConcurrentResolve(t *testing.T) {
	registry := NewLimitRegistry()
	inner := &invokeReleaseStub{}
	id := LimitIdentity{PublicModel: "a", Path: "0", Upstream: "u", UpstreamModel: "m"}

	registry.SetActiveLimits(map[LimitIdentity]struct{}{id: {}})
	registry.BeginStaging()
	// Staging compile leaves the wrapper without a cached slot (reload candidate graph).
	staged := Limit(inner, 2, WithLimitRegistry(registry), WithLimitIdentity(id)).(*limitModel)
	if staged.slot.Load() != nil {
		t.Fatal("expected nil slot while limit registry is staging")
	}
	registry.CommitStaging(map[LimitIdentity]struct{}{id: {}})

	const workers = 32
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < 150; j++ {
				if staged.tryAcquire() {
					slot := staged.ensureSlot()
					staged.releaseInflight(slot)
				}
			}
		}()
	}
	wg.Wait()
	if staged.ensureSlot() == nil {
		t.Fatal("expected resolved slot")
	}
}

// invokeReleaseStub returns an empty JSON body so limit() can hand off releases.
type invokeReleaseStub struct{}

func (invokeReleaseStub) Label() string { return "m" }

func (invokeReleaseStub) Startup(context.Context) error { return nil }

func (invokeReleaseStub) Ping(context.Context) (bool, error) { return true, nil }

func (invokeReleaseStub) Loaded(context.Context) (bool, error) { return true, nil }

func (invokeReleaseStub) Invoke(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       http.NoBody,
	}, nil
}
