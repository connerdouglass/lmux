package routing

import (
	"context"
	"time"
)

// DrainTimeout is the maximum time to wait for in-flight requests on a retired graph.
const DrainTimeout = 2 * time.Minute

type shutdownNode interface {
	shutdownNode(ctx context.Context)
}

type childModels interface {
	routingChildModels() []Model
}

// Shutdown stops background work for a model tree.
func Shutdown(ctx context.Context, model Model) {
	shutdownWalk(ctx, model, map[Model]struct{}{})
}

func ShutdownAll(ctx context.Context, models map[string]Model) {
	seen := map[Model]struct{}{}
	for _, model := range models {
		shutdownWalk(ctx, model, seen)
	}
}

func shutdownWalk(ctx context.Context, model Model, seen map[Model]struct{}) {
	if model == nil {
		return
	}
	if _, ok := seen[model]; ok {
		return
	}
	seen[model] = struct{}{}

	if s, ok := model.(shutdownNode); ok {
		s.shutdownNode(ctx)
	}

	if c, ok := model.(childModels); ok {
		for _, child := range c.routingChildModels() {
			shutdownWalk(ctx, child, seen)
		}
	}
}
