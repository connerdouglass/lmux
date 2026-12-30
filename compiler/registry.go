package compiler

import (
	"fmt"
	"strings"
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

	return fmt.Sprintf(
		"%s(%s) -> %s",
		f.Name,
		strings.Join(params, ", "),
		f.Returns,
	)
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
	if err := f.ValidateArity(len(args)); err != nil {
		return err
	}

	for i, arg := range args {
		var expected Type

		if i < len(f.Params) {
			expected = f.Params[i].Type
		} else {
			expected = f.Variadic.Type
		}

		if arg == nil {
			return fmt.Errorf("%s: argument %d is nil", f.Name, i+1)
		}

		if arg.Type() != expected {
			return fmt.Errorf("%s: argument %d: expected %s, got %s", f.Name, i+1, expected, arg.Type())
		}
	}

	return nil
}

type Registry struct {
	functions map[string]Function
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

	if f.Returns == TypeInvalid {
		return fmt.Errorf("%s: invalid return type", f.Name)
	}

	for _, p := range f.Params {
		if p.Type == TypeInvalid {
			return fmt.Errorf("%s: invalid parameter type", f.Name)
		}
	}

	if f.Variadic != nil {
		if f.Variadic.Min < 0 || f.Variadic.Type == TypeInvalid {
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

	if err := f.Validate(args); err != nil {
		return nil, err
	}

	result, err := f.Compile(args)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}

	if result == nil || result.Type() != f.Returns {
		return nil, fmt.Errorf("%s: compiler returned invalid value; expected %s", name, f.Returns)
	}

	return result, nil
}
