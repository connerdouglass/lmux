package compiler

import (
	"fmt"

	"github.com/connerdouglass/lmux/routing"
)

func RegisterBuiltins(registry *Registry) error {
	functions := []Function{
		modelCombinator(
			"priority",
			"Try models sequentially in declaration order.",
			routing.Priority,
		),

		modelCombinator(
			"random",
			"Try models sequentially in randomized order.",
			routing.Random,
		),

		modelCombinator(
			"race",
			"Execute models concurrently; first output wins.",
			routing.Race,
		),

		{
			Name: "healthy",
			Description: "Exclude a model when its cached " +
				"health status is unhealthy.",
			Params: []Parameter{
				{Name: "model", Type: TypeModel},
				{Name: "interval", Type: TypeDuration},
			},
			Returns: TypeModel,
			Compile: compileHealthy,
		},

		{
			Name:        "label",
			Description: "Add a label to a model.",
			Params: []Parameter{
				{Name: "label", Type: TypeString},
				{Name: "model", Type: TypeModel},
			},
			Returns: TypeModel,
			Compile: compileLabel,
		},
	}

	for _, function := range functions {
		if err := registry.Register(function); err != nil {
			return err
		}
	}

	return nil
}

func modelCombinator(
	name string,
	description string,
	constructor func(...routing.Model) routing.Model,
) Function {
	return Function{
		Name:        name,
		Description: description,

		Variadic: &VariadicParameter{
			Name: "models",
			Type: TypeModel,
			Min:  1,
		},

		Returns: TypeModel,

		Compile: func(args []Value) (Value, error) {
			models := make([]routing.Model, 0, len(args))

			for _, arg := range args {
				model, err := AsModel(arg)
				if err != nil {
					return nil, err
				}

				models = append(models, model)
			}

			return ModelValue{
				Model: constructor(models...),
			}, nil
		},
	}
}

func compileHealthy(args []Value) (Value, error) {
	model, err := AsModel(args[0])
	if err != nil {
		return nil, err
	}

	interval, err := AsDuration(args[1])
	if err != nil {
		return nil, err
	}

	if interval <= 0 {
		return nil, fmt.Errorf("health check interval must be positive")
	}

	return ModelValue{
		Model: routing.Healthy(model, interval),
	}, nil
}

func compileLabel(args []Value) (Value, error) {
	label, err := AsString(args[0])
	if err != nil {
		return nil, err
	}

	model, err := AsModel(args[1])
	if err != nil {
		return nil, err
	}

	return ModelValue{
		Model: routing.Label(label, model),
	}, nil
}
