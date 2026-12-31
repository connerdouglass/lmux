package compiler

import (
	"fmt"
	"sort"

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

		modelCombinator(
			"loaded",
			"Choose the first model that is already loaded in memory.",
			routing.Loaded,
		),

		{
			Name:        "if",
			Description: "Conditionally choose a value.",
			Params: []Parameter{
				{Name: "condition", Type: TypeBool},
				{Name: "then", Type: Generic("T")},
				{Name: "else", Type: Generic("T")},
			},
			Returns: Generic("T"),
			Compile: compileIf,
		},

		{
			Name:        "and",
			Description: "Logical AND.",
			Variadic: &VariadicParameter{
				Name: "models",
				Type: TypeBool,
				Min:  1,
			},
			Returns: TypeBool,
			Compile: compileAnd,
		},

		{
			Name:        "eq",
			Description: "Check if two values are equal.",
			Params: []Parameter{
				{Name: "a", Type: Generic("T")},
				{Name: "b", Type: Generic("T")},
			},
			Returns: TypeBool,
			Compile: compileEq,
		},

		{
			Name:        "or",
			Description: "Logical OR.",
			Variadic: &VariadicParameter{
				Name: "models",
				Type: TypeBool,
				Min:  1,
			},
			Returns: TypeBool,
			Compile: compileOr,
		},

		{
			Name:        "not",
			Description: "Logical NOT.",
			Params: []Parameter{
				{Name: "condition", Type: TypeBool},
			},
			Returns: TypeBool,
			Compile: compileNot,
		},

		{
			Name: "healthy",
			Description: "Exclude a model when its cached " +
				"health status is unhealthy.",
			Params: []Parameter{
				{Name: "model", Type: TypeModel},
				{Name: "interval", Type: TypeDuration},
			},
			Returns: TypeModel,
			Compile: compileHealthyFor(registry),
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

		{
			Name:        "limit",
			Description: "Cap concurrent in-flight requests for a model.",
			Params: []Parameter{
				{Name: "model", Type: TypeModel},
				{Name: "max", Type: TypeNumber},
			},
			Returns: TypeModel,
			Compile: compileLimitFor(registry),
		},

		{
			Name:        "override",
			Description: "Override fields in the request payload sent upstream.",
			Params: []Parameter{
				{Name: "model", Type: TypeModel},
				{Name: "values", Type: TypeMap},
			},
			Returns: TypeModel,
			Compile: compileOverride,
		},

		{
			Name:        "match",
			Description: "Choose a value from a map using a string key.",
			Params: []Parameter{
				{Name: "key", Type: TypeString},
				{Name: "cases", Type: TypeMap},
			},
			ReturnsFrom: matchReturnType,
			Check:       checkMatch,
			Compile:     compileMatch,
		},

		{
			Name:        "classify",
			Description: "Route a request by asking a classifier model to choose a rule.",
			Params: []Parameter{
				{Name: "classifier", Type: TypeModel},
				{Name: "rules", Type: TypeMap},
			},
			Variadic: &VariadicParameter{
				Name: "fallback",
				Type: TypeModel,
				Min:  0,
			},
			Returns: TypeModel,
			Check:   checkClassify,
			Compile: compileClassify,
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

func compileLimitFor(registry *Registry) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		return compileLimit(registry, args)
	}
}

func limitOptions(registry *Registry, identity routing.LimitIdentity) []routing.LimitOption {
	var opts []routing.LimitOption
	if registry != nil && registry.limitRegistry != nil {
		opts = append(opts, routing.WithLimitRegistry(registry.limitRegistry))
	}
	if identity.PublicModel != "" || identity.Path != "" {
		opts = append(opts, routing.WithLimitIdentity(identity))
	}
	return opts
}

func compileHealthyFor(registry *Registry) func([]Value) (Value, error) {
	return func(args []Value) (Value, error) {
		return compileHealthy(registry, args)
	}
}

func compileHealthy(registry *Registry, args []Value) (Value, error) {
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
		Model: routing.Healthy(model, interval, healthyOptions(registry)...),
	}, nil
}

func healthyOptions(registry *Registry) []routing.HealthyOption {
	if registry == nil || registry.healthRegistry == nil {
		return nil
	}
	return []routing.HealthyOption{
		routing.WithHealthRegistry(registry.healthRegistry),
	}
}

func compileLimit(registry *Registry, args []Value) (Value, error) {
	model, err := AsModel(args[0])
	if err != nil {
		return nil, err
	}

	max, err := AsNumber(args[1])
	if err != nil {
		return nil, err
	}

	if max != float64(int64(max)) || max < 1 {
		return nil, fmt.Errorf(
			"limit concurrency must be a positive whole number",
		)
	}

	identity := limitIdentity(registry, model, int32(max))

	return ModelValue{
		Model: routing.Limit(model, int(max), limitOptions(registry, identity)...),
	}, nil
}

func limitIdentity(registry *Registry, model routing.Model, max int32) routing.LimitIdentity {
	upstream, upstreamModel := routing.UpstreamLabels(model)
	identity := routing.LimitIdentity{
		Upstream:      upstream,
		UpstreamModel: upstreamModel,
		Max:           max,
	}
	if registry == nil || registry.compilation == nil {
		return identity
	}
	identity.PublicModel = registry.compilation.limitPublicModel
	identity.Path = registry.compilation.currentLimitPath()
	return identity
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

func compileOverride(args []Value) (Value, error) {
	model, err := AsModel(args[0])
	if err != nil {
		return nil, err
	}

	values, err := AsMap(args[1])
	if err != nil {
		return nil, err
	}

	overrides, err := jsonMap(values)
	if err != nil {
		return nil, err
	}

	return ModelValue{
		Model: routing.Override(model, overrides),
	}, nil
}

func jsonMap(values MapValue) (map[string]any, error) {
	overrides := make(map[string]any, len(values))

	for key, value := range values {
		converted, err := jsonValue(value)
		if err != nil {
			return nil, fmt.Errorf("override key %q: %w", key, err)
		}

		overrides[key] = converted
	}

	return overrides, nil
}

func jsonValue(value Value) (any, error) {
	switch value := value.(type) {
	case StringValue:
		return string(value), nil
	case NumberValue:
		return float64(value), nil
	case BoolValue:
		return bool(value), nil
	case MapValue:
		return jsonMap(value)
	default:
		return nil, fmt.Errorf("cannot use %s in a request override", value.Type())
	}
}

func compileIf(args []Value) (Value, error) {
	condition, err := AsBool(args[0])
	if err != nil {
		return nil, err
	}

	if condition {
		return args[1], nil
	}
	return args[2], nil
}

func compileAnd(args []Value) (Value, error) {
	for _, arg := range args {
		condition, err := AsBool(arg)
		if err != nil {
			return nil, err
		}

		if !condition {
			return BoolValue(false), nil
		}
	}
	return BoolValue(true), nil
}

func compileOr(args []Value) (Value, error) {
	for _, arg := range args {
		condition, err := AsBool(arg)
		if err != nil {
			return nil, err
		}

		if condition {
			return BoolValue(true), nil
		}
	}
	return BoolValue(false), nil
}

func compileNot(args []Value) (Value, error) {
	condition, err := AsBool(args[0])
	if err != nil {
		return nil, err
	}

	return BoolValue(!condition), nil
}

func matchReturnType(args []Value) (Type, error) {
	cases, err := matchCases(args)
	if err != nil {
		return TypeInvalid, err
	}

	keys := make([]string, 0, len(cases))
	for key := range cases {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var result Type
	for _, key := range keys {
		value := cases[key]
		if value == nil {
			return TypeInvalid, fmt.Errorf("case %q is nil", key)
		}
		if result == TypeInvalid {
			result = value.Type()
			continue
		}
		if value.Type() != result {
			return TypeInvalid, fmt.Errorf(
				"case %q: expected %s, got %s",
				key, result, value.Type(),
			)
		}
	}

	if result == TypeInvalid {
		return TypeInvalid, fmt.Errorf("match requires at least 1 case")
	}

	return result, nil
}

func checkMatch(args []Value) error {
	_, err := matchReturnType(args)
	return err
}

func compileMatch(args []Value) (Value, error) {
	key, err := AsString(args[0])
	if err != nil {
		return nil, err
	}

	cases, err := matchCases(args)
	if err != nil {
		return nil, err
	}

	value, ok := cases[key]
	if !ok {
		return nil, fmt.Errorf("no match for %q", key)
	}

	return value, nil
}

func matchCases(args []Value) (MapValue, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("match requires 2 arguments")
	}

	cases, ok := args[1].(MapValue)
	if !ok {
		return nil, fmt.Errorf("expected map, got %s", args[1].Type())
	}

	return cases, nil
}

func checkClassify(args []Value) error {
	if len(args) < 2 || len(args) > 3 {
		return fmt.Errorf("classify requires 2 or 3 arguments, got %d", len(args))
	}

	rules, err := AsMap(args[1])
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		return fmt.Errorf("classify requires at least 1 rule")
	}

	for key, value := range rules {
		if value == nil || value.Type() != TypeModel {
			got := TypeInvalid
			if value != nil {
				got = value.Type()
			}
			return fmt.Errorf("rule %q: expected model, got %s", key, got)
		}
	}

	return nil
}

func compileClassify(args []Value) (Value, error) {
	classifier, err := AsModel(args[0])
	if err != nil {
		return nil, err
	}

	ruleValues, err := AsMap(args[1])
	if err != nil {
		return nil, err
	}

	rules := make(map[string]routing.Model, len(ruleValues))
	for key, value := range ruleValues {
		model, err := AsModel(value)
		if err != nil {
			return nil, fmt.Errorf("rule %q: %w", key, err)
		}
		rules[key] = model
	}

	var fallback routing.Model
	if len(args) == 3 {
		fallback, err = AsModel(args[2])
		if err != nil {
			return nil, err
		}
	}

	return ModelValue{
		Model: routing.Classify(classifier, rules, fallback),
	}, nil
}

func compileEq(args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("eq requires 2 arguments")
	}

	if args[0].Type() != args[1].Type() {
		return nil, fmt.Errorf("eq requires arguments of the same type")
	}

	switch args[0].Type() {
	case TypeString:
		return BoolValue(args[0].(StringValue) == args[1].(StringValue)), nil
	case TypeNumber:
		return BoolValue(args[0].(NumberValue) == args[1].(NumberValue)), nil
	case TypeDuration:
		return BoolValue(args[0].(DurationValue) == args[1].(DurationValue)), nil
	default:
		return BoolValue(args[0] == args[1]), nil
	}
}
