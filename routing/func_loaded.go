package routing

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/connerdouglass/lmux/logging"
)

func Loaded(models ...Model) Model {
	return &loadedModel{
		models: models,
	}
}

type loadedModel struct {
	models      []Model
	startupOnce startupOnce
}

func (lm *loadedModel) Label() string {
	if len(lm.models) == 1 {
		return lm.models[0].Label()
	}
	return "loaded"
}

func (lm *loadedModel) InnerForMetrics() Model {
	if len(lm.models) == 1 {
		return lm.models[0]
	}
	return nil
}

func (lm *loadedModel) Startup(ctx context.Context) error {
	return lm.startupOnce.Startup(ctx, lm.models)
}

func (lm *loadedModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking loaded model", "candidates", len(lm.models))

	if len(lm.models) == 0 {
		return nil, ErrNoModels
	}

	var allErrors []error
	var lastProbed Model
	var lastInvoked Model

	for i, model := range lm.models {
		lastProbed = model
		loaded, err := model.Loaded(req.Context())
		if err != nil {
			logger.Warn("loaded check failed",
				"index", i,
				"model", model.Label(),
				"error", err,
			)
			if i < len(lm.models)-1 {
				RecordFailover(req, model, err)
			}
			allErrors = append(allErrors, fmt.Errorf(
				"%s: %w",
				model.Label(),
				err,
			))
			continue
		}

		SetModelLoadedGauge(model, loaded)

		if !loaded {
			logger.Debug("skipping unloaded model",
				"index", i,
				"model", model.Label(),
			)
			continue
		}

		logger.Debug("selected loaded model",
			"index", i,
			"model", model.Label(),
		)
		res, err := model.Invoke(req)
		if err != nil {
			lastInvoked = model
			if i < len(lm.models)-1 {
				RecordFailover(req, model, err)
			}
			allErrors = append(allErrors, fmt.Errorf(
				"%s: %w",
				model.Label(),
				err,
			))
			continue
		}
		return res, nil
	}

	if len(allErrors) > 0 {
		errorsToJoin := allErrors
		if lastInvoked == nil {
			errorsToJoin = append([]error{ErrNotLoaded}, allErrors...)
		}
		joined := errors.Join(errorsToJoin...)
		candidate := lastProbed
		if lastInvoked != nil {
			candidate = lastInvoked
		}
		return nil, wrapFailedCandidate(candidate, joined)
	}

	return nil, wrapFailedCandidate(MetricsNoUpstreamModel, ErrNotLoaded)
}

func (lm *loadedModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, lm.models)
}

func (lm *loadedModel) Loaded(ctx context.Context) (bool, error) {
	return loadedAny(ctx, lm.models)
}

func loadedAny(ctx context.Context, models []Model) (bool, error) {
	var allErrors []error

	for _, model := range models {
		loaded, err := model.Loaded(ctx)
		if err != nil {
			allErrors = append(allErrors, err)
			continue
		}
		if loaded {
			return true, nil
		}
	}

	if len(allErrors) > 0 {
		return false, errors.Join(allErrors...)
	}

	return false, nil
}
