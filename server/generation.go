package server

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/connerdouglass/lmux/routing"
)

type graphGeneration struct {
	number       uint64
	configHash   string
	publicModels map[string]routing.Model

	inflight sync.WaitGroup
	cancel   context.CancelFunc
}

func newGraphGeneration(
	rootCtx context.Context,
	number uint64,
	configHash string,
	publicModels map[string]routing.Model,
) (*graphGeneration, error) {
	genCtx, cancel := context.WithCancel(rootCtx)
	gen := &graphGeneration{
		number:       number,
		configHash:   configHash,
		publicModels: publicModels,
		cancel:       cancel,
	}

	for label, model := range publicModels {
		if err := model.Startup(genCtx); err != nil {
			cancel()
			return nil, fmt.Errorf("startup model '%s': %w", label, err)
		}
	}

	return gen, nil
}

func (g *graphGeneration) acquire() {
	g.inflight.Add(1)
}

func (g *graphGeneration) release() {
	g.inflight.Done()
}

func (g *graphGeneration) retire() {
	if g.cancel != nil {
		g.cancel()
	}
	routing.ShutdownAll(context.Background(), g.publicModels)
}

func (g *graphGeneration) waitDrain(timeout context.Context) {
	done := make(chan struct{})
	go func() {
		g.inflight.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-timeout.Done():
	}
}

var generationCounter atomic.Uint64
