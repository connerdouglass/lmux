package routing

import (
	"context"
	"errors"
	"net/http"

	"github.com/connerdouglass/lmux/logging"
)

func Priority(models ...Model) Model {
	return priorityModel(models)
}

type priorityModel []Model

func (pm priorityModel) Startup(ctx context.Context) error {
	return nil
}

func (pm priorityModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking priority model", "candidates", len(pm))

	if len(pm) == 0 {
		return nil, ErrNoModels
	}

	var allErrors []error

	for i, model := range pm {
		logger.Debug("trying priority candidate", "index", i)

		res, err := model.Invoke(req)
		if err != nil {
			logger.Warn("priority candidate failed",
				"index", i,
				"error", err,
			)
			allErrors = append(allErrors, err)
			continue
		}

		logger.Debug("priority candidate succeeded", "index", i)
		return res, nil
	}

	return nil, errors.Join(allErrors...)
}

func (pm priorityModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, pm)
}
