package compiler

import (
	"fmt"
	"time"

	"github.com/connerdouglass/lmux/routing"
)

type Type uint8

const (
	TypeInvalid Type = iota
	TypeModel
	TypeString
	TypeNumber
	TypeDuration
	TypeBool
)

func (t Type) String() string {
	switch t {
	case TypeModel:
		return "model"
	case TypeString:
		return "string"
	case TypeNumber:
		return "number"
	case TypeDuration:
		return "duration"
	case TypeBool:
		return "bool"
	default:
		return "invalid"
	}
}

type Value interface {
	Type() Type
}

type ModelValue struct {
	Model routing.Model
}

func (ModelValue) Type() Type { return TypeModel }

type StringValue string

func (StringValue) Type() Type { return TypeString }

type NumberValue float64

func (NumberValue) Type() Type { return TypeNumber }

type DurationValue time.Duration

func (DurationValue) Type() Type { return TypeDuration }

type BoolValue bool

func (BoolValue) Type() Type { return TypeBool }

func AsModel(v Value) (routing.Model, error) {
	if model, ok := v.(ModelValue); ok {
		return model.Model, nil
	}
	return nil, fmt.Errorf("expected model, got %s", v.Type())
}

func AsString(v Value) (string, error) {
	if s, ok := v.(StringValue); ok {
		return string(s), nil
	}
	return "", fmt.Errorf("expected string, got %s", v.Type())
}

func AsNumber(v Value) (float64, error) {
	if n, ok := v.(NumberValue); ok {
		return float64(n), nil
	}
	return 0, fmt.Errorf("expected number, got %s", v.Type())
}

func AsDuration(v Value) (time.Duration, error) {
	if d, ok := v.(DurationValue); ok {
		return time.Duration(d), nil
	}
	return 0, fmt.Errorf("expected duration, got %s", v.Type())
}
