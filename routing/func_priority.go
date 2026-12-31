package routing

import (
	"context"
	"errors"
	"net/http"

	"github.com/connerdouglass/lmux/logging"
)

func Priority(models ...Model) Model {
	return &priorityModel{
		models: models,
	}
}

type priorityModel struct {
	models      []Model
	startupOnce startupOnce
}

func (pm *priorityModel) Label() string {
	return "priority"
}

func (pm *priorityModel) routingChildModels() []Model {
	return pm.models
}

func (pm *priorityModel) Startup(ctx context.Context) error {
	return pm.startupOnce.Startup(ctx, pm.models)
}

func (pm *priorityModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking priority model", "candidates", len(pm.models))

	if len(pm.models) == 0 {
		return nil, ErrNoModels
	}

	var allErrors []error

	for i, model := range pm.models {
		logger.Debug("trying priority candidate", "index", i)

		res, err := model.Invoke(req)
		if err != nil {
			logger.Warn("priority candidate failed",
				"index", i,
				"error", err,
			)
			if i < len(pm.models)-1 {
				RecordFailover(req, model, err)
			}
			allErrors = append(allErrors, err)
			continue
		}

		logger.Debug("priority candidate succeeded", "index", i)
		return res, nil
	}

	return nil, errors.Join(allErrors...)
}

func (pm *priorityModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, pm.models)
}

func (pm *priorityModel) Loaded(ctx context.Context) (bool, error) {
	return loadedAny(ctx, pm.models)
}
