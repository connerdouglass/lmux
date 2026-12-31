package compiler

import (
	"fmt"
	"strings"

	"github.com/connerdouglass/lmux/routing"
)

type Parameter struct {
	Name string
	Type Type
}

type VariadicParameter struct {
	Name string
	Type Type
	Min  int
}

type Function struct {
	Name        string
	Description string
	Params      []Parameter
	Variadic    *VariadicParameter
	Returns     Type
	ReturnsFrom func(args []Value) (Type, error)
	Check       func(args []Value) error
	Compile     func(args []Value) (Value, error)
}

func (f Function) Signature() string {
	params := make([]string, 0, len(f.Params)+1)

	for _, p := range f.Params {
		params = append(params, fmt.Sprintf("%s: %s", p.Name, p.Type))
	}

	if f.Variadic != nil {
		params = append(params, fmt.Sprintf(
			"%s: %s...",
			f.Variadic.Name,
			f.Variadic.Type,
		))
	}

	returns := f.Returns.String()
	if f.ReturnsFrom != nil {
		returns = "inferred"
	}

	return fmt.Sprintf(
		"%s(%s) -> %s",
		f.Name,
		strings.Join(params, ", "),
		returns,
	)
}

// ModelArgument reports whether argument i expects a model value.
func (f Function) ModelArgument(index int) bool {
	if index < len(f.Params) {
		return f.Params[index].Type == TypeModel
	}
	if f.Variadic == nil {
		return false
	}
	if index < len(f.Params)+f.Variadic.Min {
		return f.Variadic.Type == TypeModel
	}
	return f.Variadic.Type == TypeModel
}

func (f Function) ValidateArity(count int) error {
	min := len(f.Params)

	if f.Variadic != nil {
		min += f.Variadic.Min

		if count < min {
			return fmt.Errorf("%s requires at least %d arguments, got %d", f.Name, min, count)
		}

		return nil
	}

	if count != min {
		return fmt.Errorf("%s requires %d arguments, got %d", f.Name, min, count)
	}

	return nil
}

func (f Function) Validate(args []Value) error {
	_, err := f.check(args)
	return err
}

func (f Function) check(args []Value) (Type, error) {
	if err := f.ValidateArity(len(args)); err != nil {
		return TypeInvalid, err
	}

	bindings := make(map[string]Type)

	for i, arg := range args {
		if arg == nil {
			return TypeInvalid, fmt.Errorf("%s: argument %d is nil", f.Name, i+1)
		}

		var expected Type
		switch {
		case i < len(f.Params):
			expected = f.Params[i].Type
		case f.Variadic != nil:
			expected = f.Variadic.Type
		default:
			return TypeInvalid, fmt.Errorf("%s: unexpected argument %d", f.Name, i+1)
		}

		if err := unify(expected, arg.Type(), bindings); err != nil {
			return TypeInvalid, fmt.Errorf("%s: argument %d: %w", f.Name, i+1, err)
		}
	}

	if f.ReturnsFrom != nil {
		returnType, err := f.ReturnsFrom(args)
		if err != nil {
			return TypeInvalid, fmt.Errorf("%s: %w", f.Name, err)
		}
		if returnType == TypeInvalid || returnType.IsGeneric() {
			return TypeInvalid, fmt.Errorf("%s: invalid return type", f.Name)
		}
		return returnType, nil
	}

	returnType, err := resolveType(f.Returns, bindings)
	if err != nil {
		return TypeInvalid, fmt.Errorf("%s: %w", f.Name, err)
	}

	return returnType, nil
}

func unify(expected Type, actual Type, bindings map[string]Type) error {
	if actual == TypeInvalid || actual.IsGeneric() {
		return fmt.Errorf("invalid argument type")
	}

	if expected.IsGeneric() {
		if bound, ok := bindings[expected.name]; ok {
			if bound != actual {
				return fmt.Errorf("expected %s, got %s", bound, actual)
			}
			return nil
		}

		bindings[expected.name] = actual
		return nil
	}

	if actual != expected {
		return fmt.Errorf("expected %s, got %s", expected, actual)
	}

	return nil
}

func resolveType(t Type, bindings map[string]Type) (Type, error) {
	if !t.IsGeneric() {
		if t == TypeInvalid {
			return TypeInvalid, fmt.Errorf("invalid return type")
		}
		return t, nil
	}

	bound, ok := bindings[t.name]
	if !ok {
		return TypeInvalid, fmt.Errorf("cannot resolve return type %s", t)
	}

	return bound, nil
}

func validParamType(t Type) bool {
	if t.IsGeneric() {
		return t.name != ""
	}
	return t != TypeInvalid
}

func mentionsGeneric(f Function, generic Type) bool {
	for _, p := range f.Params {
		if p.Type == generic {
			return true
		}
	}

	return f.Variadic != nil && f.Variadic.Type == generic
}

type Registry struct {
	functions map[string]Function

	limitRegistry  *routing.LimitRegistry
	healthRegistry *routing.HealthRegistry

	compilation *compilation
}

func NewRegistry() *Registry {
	return &Registry{
		functions: make(map[string]Function),
	}
}

func (r *Registry) Register(f Function) error {
	if f.Name == "" {
		return fmt.Errorf("function name cannot be empty")
	}

	if f.Compile == nil {
		return fmt.Errorf("%s: missing compiler", f.Name)
	}

	if f.ReturnsFrom == nil {
		if !validParamType(f.Returns) {
			return fmt.Errorf("%s: invalid return type", f.Name)
		}

		if f.Returns.IsGeneric() && !mentionsGeneric(f, f.Returns) {
			return fmt.Errorf("%s: return type %s is not bound by any parameter", f.Name, f.Returns)
		}
	}

	for _, p := range f.Params {
		if !validParamType(p.Type) {
			return fmt.Errorf("%s: invalid parameter type", f.Name)
		}
	}

	if f.Variadic != nil {
		if f.Variadic.Min < 0 || !validParamType(f.Variadic.Type) {
			return fmt.Errorf("%s: invalid variadic parameter", f.Name)
		}
	}

	if _, exists := r.functions[f.Name]; exists {
		return fmt.Errorf("function %q already registered", f.Name)
	}

	r.functions[f.Name] = f
	return nil
}

func (r *Registry) Lookup(name string) (Function, bool) {
	f, ok := r.functions[name]
	return f, ok
}

func (r *Registry) Invoke(name string, args []Value) (Value, error) {
	f, ok := r.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("undefined function %q", name)
	}

	returnType, err := f.check(args)
	if err != nil {
		return nil, err
	}

	if f.Check != nil {
		if err := f.Check(args); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}

	if AllStatic(args) {
		concrete, err := EvalAll(StartupContext(), args)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		result, err := f.Compile(concrete)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		if result == nil || result.Type() != returnType {
			return nil, fmt.Errorf("%s: compiler returned invalid value; expected %s", name, returnType)
		}

		return result, nil
	}

	return deferredCall{
		function: f,
		args:     args,
		typ:      returnType,
	}, nil
}
