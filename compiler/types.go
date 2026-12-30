package compiler

import (
	"fmt"
	"time"

	"github.com/connerdouglass/lmux/routing"
)

type typeKind uint8

const (
	kindInvalid typeKind = iota
	kindModel
	kindString
	kindNumber
	kindDuration
	kindBool
	kindMap
	kindGeneric
)

// Type is either a concrete value type or a generic type variable.
type Type struct {
	kind typeKind
	name string
}

var (
	TypeInvalid  Type
	TypeModel    = Type{kind: kindModel}
	TypeString   = Type{kind: kindString}
	TypeNumber   = Type{kind: kindNumber}
	TypeDuration = Type{kind: kindDuration}
	TypeBool     = Type{kind: kindBool}
	TypeMap      = Type{kind: kindMap}
)

// Generic returns a type variable. Parameters that share a variable
// must receive the same concrete type.
func Generic(name string) Type {
	return Type{kind: kindGeneric, name: name}
}

func (t Type) IsGeneric() bool {
	return t.kind == kindGeneric
}

func (t Type) String() string {
	switch t.kind {
	case kindModel:
		return "model"
	case kindString:
		return "string"
	case kindNumber:
		return "number"
	case kindDuration:
		return "duration"
	case kindBool:
		return "bool"
	case kindMap:
		return "map"
	case kindGeneric:
		if t.name == "" {
			return "invalid"
		}
		return t.name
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

type MapValue map[string]Value

func (MapValue) Type() Type { return TypeMap }

func AsModel(v Value) (routing.Model, error) {
	if model, ok := v.(ModelValue); ok {
		return model.Model, nil
	}
	return nil, fmt.Errorf("expected model, got %s", v.Type())
}

func AsBool(v Value) (bool, error) {
	if b, ok := v.(BoolValue); ok {
		return bool(b), nil
	}
	return false, fmt.Errorf("expected bool, got %s", v.Type())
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

func AsMap(v Value) (MapValue, error) {
	if m, ok := v.(MapValue); ok {
		return m, nil
	}
	return nil, fmt.Errorf("expected map, got %s", v.Type())
}
