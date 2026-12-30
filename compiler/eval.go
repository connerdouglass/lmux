package compiler

import (
	"fmt"
	"net/http"
)

// EvalContext carries the inputs available while resolving a value.
// A nil request means evaluation is happening at compile or startup time.
type EvalContext struct {
	Request *http.Request
}

func StartupContext() *EvalContext {
	return &EvalContext{}
}

func RequestContext(req *http.Request) *EvalContext {
	return &EvalContext{Request: req}
}

type deferredCall struct {
	function Function
	args     []Value
	typ      Type
}

func (c deferredCall) Type() Type { return c.typ }

func (c deferredCall) IsStatic() bool { return false }

func (c deferredCall) Eval(ctx *EvalContext) (Value, error) {
	args, err := EvalAll(ctx, c.args)
	if err != nil {
		return nil, err
	}

	result, err := c.function.Compile(args)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.function.Name, err)
	}
	if result == nil || result.Type() != c.typ {
		return nil, fmt.Errorf("%s: compiler returned invalid value; expected %s", c.function.Name, c.typ)
	}

	return Eval(ctx, result)
}

type requestField struct {
	name string
}

func (f requestField) Type() Type { return TypeString }

func (f requestField) IsStatic() bool { return false }

func (f requestField) Eval(ctx *EvalContext) (Value, error) {
	if ctx == nil || ctx.Request == nil {
		return nil, fmt.Errorf("request.%s is only available during request handling", f.name)
	}

	switch f.name {
	case "endpoint":
		return StringValue(ctx.Request.URL.Path), nil
	default:
		return nil, fmt.Errorf("unknown request field %q", f.name)
	}
}

func Eval(ctx *EvalContext, value Value) (Value, error) {
	if value == nil {
		return nil, fmt.Errorf("missing value")
	}
	if ctx == nil {
		ctx = StartupContext()
	}
	return value.Eval(ctx)
}

func EvalAll(ctx *EvalContext, values []Value) ([]Value, error) {
	out := make([]Value, len(values))
	for i, value := range values {
		evaluated, err := Eval(ctx, value)
		if err != nil {
			return nil, err
		}
		out[i] = evaluated
	}
	return out, nil
}

func IsStatic(value Value) bool {
	return value != nil && value.IsStatic()
}

func AllStatic(values []Value) bool {
	for _, value := range values {
		if !IsStatic(value) {
			return false
		}
	}
	return true
}
