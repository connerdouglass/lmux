package routing

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"

	"github.com/connerdouglass/lmux/logging"
)

func Random(models ...Model) Model {
	return randomModel(models)
}

type randomModel []Model

func (rm randomModel) Startup(ctx context.Context) error {
	return nil
}

func (rm randomModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking random model", "candidates", len(rm))

	if len(rm) == 0 {
		return nil, ErrNoModels
	}

	// Put all the indices in a slice and shuffle it
	indices := make([]int, len(rm))
	for i := range indices {
		indices[i] = i
	}
	rand.Shuffle(len(indices), func(i, j int) {
		indices[i], indices[j] = indices[j], indices[i]
	})

	logger.Debug("shuffled random candidates", "order", indices)

	var allErrors []error

	for _, i := range indices {
		logger.Debug("trying random candidate", "index", i)

		model := rm[i]
		res, err := model.Invoke(req)
		if err != nil {
			logger.Warn("random candidate failed",
				"index", i,
				"error", err,
			)
			allErrors = append(allErrors, err)
			continue
		}

		logger.Debug("random candidate succeeded", "index", i)
		return res, nil
	}

	return nil, errors.Join(allErrors...)
}

func (rm randomModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, rm)
}
