package routing

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"

	"github.com/connerdouglass/lmux/logging"
)

func Random(models ...Model) Model {
	return &randomModel{
		models: models,
	}
}

type randomModel struct {
	models      []Model
	startupOnce startupOnce
}

func (rm *randomModel) Label() string {
	return "random"
}

func (rm *randomModel) routingChildModels() []Model {
	return rm.models
}

func (rm *randomModel) Startup(ctx context.Context) error {
	return rm.startupOnce.Startup(ctx, rm.models)
}

func (rm *randomModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking random model", "candidates", len(rm.models))

	if len(rm.models) == 0 {
		return nil, ErrNoModels
	}

	// Put all the indices in a slice and shuffle it
	indices := make([]int, len(rm.models))
	for i := range indices {
		indices[i] = i
	}
	rand.Shuffle(len(indices), func(i, j int) {
		indices[i], indices[j] = indices[j], indices[i]
	})

	logger.Debug("shuffled random candidates", "order", indices)

	var allErrors []error
	var lastTried Model

	for attempt, i := range indices {
		logger.Debug("trying random candidate", "index", i)

		model := rm.models[i]
		lastTried = model
		res, err := model.Invoke(req)
		if err != nil {
			logger.Warn("random candidate failed",
				"index", i,
				"error", err,
			)
			if attempt < len(indices)-1 {
				RecordFailover(req, model, err)
			}
			allErrors = append(allErrors, err)
			continue
		}

		logger.Debug("random candidate succeeded", "index", i)
		return res, nil
	}

	if lastTried == nil {
		return nil, errors.Join(allErrors...)
	}
	return nil, wrapFailedCandidate(lastTried, errors.Join(allErrors...))
}

func (rm *randomModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, rm.models)
}

func (rm *randomModel) Loaded(ctx context.Context) (bool, error) {
	return loadedAny(ctx, rm.models)
}
