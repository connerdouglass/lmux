package routing

import (
	"context"
	"net/http"
)

func Label(label string, model Model) Model {
	return &labelModel{
		label: label,
		model: model,
	}
}

type labelModel struct {
	label string
	model Model
}

func (lm *labelModel) Label() string {
	return lm.label
}

func (lm *labelModel) routingChildModels() []Model {
	return []Model{lm.model}
}

func (lm *labelModel) InnerForMetrics() Model {
	return lm.model
}

func (hm *labelModel) Startup(ctx context.Context) error {
	return hm.model.Startup(ctx)
}

func (hm *labelModel) Invoke(req *http.Request) (*http.Response, error) {
	return hm.model.Invoke(req)
}

func (hm *labelModel) Ping(ctx context.Context) (bool, error) {
	return hm.model.Ping(ctx)
}

func (hm *labelModel) Loaded(ctx context.Context) (bool, error) {
	return hm.model.Loaded(ctx)
}
