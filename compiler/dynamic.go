package compiler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/connerdouglass/lmux/routing"
)

// dynamicModel delays model selection until a request is available.
type dynamicModel struct {
	expr       Value
	candidates []routing.Model
}

func (m *dynamicModel) Label() string {
	return "dynamic"
}

func (m *dynamicModel) Startup(ctx context.Context) error {
	for _, candidate := range m.candidates {
		if err := candidate.Startup(ctx); err != nil {
			return fmt.Errorf("startup model %q: %w", candidate.Label(), err)
		}
	}
	return nil
}

func (m *dynamicModel) Invoke(req *http.Request) (*http.Response, error) {
	value, err := Eval(RequestContext(req), m.expr)
	if err != nil {
		return nil, err
	}

	model, err := AsModel(value)
	if err != nil {
		return nil, err
	}
	if model == nil {
		return nil, fmt.Errorf("dynamic model resolved to nil")
	}

	return model.Invoke(req)
}

func (m *dynamicModel) Ping(ctx context.Context) (bool, error) {
	if len(m.candidates) == 0 {
		return false, nil
	}

	for _, candidate := range m.candidates {
		healthy, err := candidate.Ping(ctx)
		if err == nil && healthy {
			return true, nil
		}
	}

	return false, nil
}

func (m *dynamicModel) Loaded(ctx context.Context) (bool, error) {
	if len(m.candidates) == 0 {
		return false, nil
	}

	for _, candidate := range m.candidates {
		loaded, err := candidate.Loaded(ctx)
		if err == nil && loaded {
			return true, nil
		}
	}

	return false, nil
}

func materializeModel(value Value) (Value, error) {
	if value == nil {
		return nil, fmt.Errorf("missing model expression")
	}
	if value.Type() != TypeModel {
		return nil, fmt.Errorf("expected model, got %s", value.Type())
	}

	if model, ok := value.(ModelValue); ok {
		if model.Model == nil {
			return nil, fmt.Errorf("model compiled to nil")
		}
		return model, nil
	}

	if IsStatic(value) {
		resolved, err := Eval(StartupContext(), value)
		if err != nil {
			return nil, err
		}
		return materializeModel(resolved)
	}

	return ModelValue{
		Model: &dynamicModel{
			expr:       value,
			candidates: collectDeferredModels(value),
		},
	}, nil
}

func collectDeferredModels(value Value) []routing.Model {
	switch value := value.(type) {
	case ModelValue:
		if value.Model == nil {
			return nil
		}
		return []routing.Model{value.Model}
	case MapValue:
		var models []routing.Model
		for _, entry := range value {
			models = append(models, collectDeferredModels(entry)...)
		}
		return models
	case deferredCall:
		var models []routing.Model
		for _, arg := range value.args {
			models = append(models, collectDeferredModels(arg)...)
		}
		return models
	default:
		return nil
	}
}
