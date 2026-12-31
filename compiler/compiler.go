package compiler

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/routing"
)

type UpstreamFactory func(upstream UpstreamConfig, modelName string) (routing.Model, error)

type Options struct {
	Registry        *Registry
	UpstreamFactory UpstreamFactory
	LookupEnv       func(string) (string, bool)
	LimitRegistry   *routing.LimitRegistry
	HealthRegistry  *routing.HealthRegistry
}

type Program struct {
	Upstreams    map[string]UpstreamConfig
	Models       map[string]routing.Model
	PublicModels map[string]routing.Model
}

type Compiler struct {
	registry        *Registry
	upstreamFactory UpstreamFactory
	lookupEnv       func(string) (string, bool)
	limitRegistry   *routing.LimitRegistry
	healthRegistry  *routing.HealthRegistry
}

// LimitRegistry returns the shared limit registry when configured.
func (c *Compiler) LimitRegistry() *routing.LimitRegistry {
	if c == nil {
		return nil
	}
	return c.limitRegistry
}

func New(opts Options) (*Compiler, error) {
	if opts.UpstreamFactory == nil {
		return nil, fmt.Errorf("upstream factory is required")
	}

	if opts.Registry == nil {
		opts.Registry = NewRegistry()

		if err := RegisterBuiltins(opts.Registry); err != nil {
			return nil, err
		}
	}

	if opts.LookupEnv == nil {
		opts.LookupEnv = os.LookupEnv
	}

	return &Compiler{
		registry:        opts.Registry,
		upstreamFactory: opts.UpstreamFactory,
		lookupEnv:       opts.LookupEnv,
		limitRegistry:   opts.LimitRegistry,
		healthRegistry:  opts.HealthRegistry,
	}, nil
}

type upstreamModelKey struct {
	Upstream string
	Model    string
}

type compilation struct {
	compiler *Compiler
	symbols  *Symbols

	resolutionStack []string

	upstreamModels map[upstreamModelKey]routing.Model

	limitPublicModel string
	limitPath        []int
}

func (c *Compiler) Compile(config *dsl.Config) (*Program, error) {
	if config == nil {
		return nil, fmt.Errorf("configuration is nil")
	}

	if c.registry != nil {
		c.registry.limitRegistry = c.limitRegistry
		c.registry.healthRegistry = c.healthRegistry
	}

	state := &compilation{
		compiler: c,
		symbols:  NewSymbols(),
		upstreamModels: make(
			map[upstreamModelKey]routing.Model,
		),
	}
	if c.registry != nil {
		c.registry.compilation = state
		defer func() { c.registry.compilation = nil }()
	}

	// Pass 1: collect declarations.
	if err := state.declare(config); err != nil {
		return nil, err
	}

	// Pass 2: compile upstream configurations.
	for _, name := range state.symbols.upstreamOrder {
		if err := state.compileUpstream(name); err != nil {
			return nil, err
		}
	}

	// Pass 3: resolve and compile all named models.
	for _, name := range state.symbols.modelOrder {
		if _, err := state.resolveModel(name); err != nil {
			return nil, err
		}
	}

	// Pass 4: construct the compiled program.
	return state.program(), nil
}

func (c *compilation) declare(config *dsl.Config) error {
	for _, decl := range config.Declarations {
		switch {
		case decl == nil:
			return fmt.Errorf("nil declaration")

		case decl.Upstream != nil && decl.Model == nil:
			if err := c.symbols.DeclareUpstream(decl.Upstream); err != nil {
				return err
			}

		case decl.Model != nil && decl.Upstream == nil:
			if err := c.symbols.DeclareModel(decl.Model); err != nil {
				return err
			}

		default:
			return fmt.Errorf("invalid declaration")
		}
	}

	return nil
}

func (c *compilation) compileUpstream(name string) error {
	symbol := c.symbols.Upstreams[name]

	config := UpstreamConfig{
		Name: name,
	}

	seen := make(map[string]bool)

	for _, field := range symbol.Declaration.Fields {
		if field == nil {
			return fmt.Errorf("upstream %q: nil field", name)
		}

		if seen[field.Name] {
			return fmt.Errorf(
				"upstream %q: duplicate field %q",
				name, field.Name,
			)
		}

		seen[field.Name] = true

		value, err := c.compileStartupString(field.Value)
		if err != nil {
			return fmt.Errorf(
				"upstream %q, field %q: %w",
				name, field.Name, err,
			)
		}

		switch field.Name {
		case "baseurl":
			config.BaseURL = value

		case "apikey":
			config.APIKey = value

		default:
			return fmt.Errorf(
				"upstream %q: unknown field %q",
				name, field.Name,
			)
		}
	}

	if err := validateBaseURL(config.BaseURL); err != nil {
		return fmt.Errorf("upstream %q: %w", name, err)
	}

	symbol.Config = config
	return nil
}

func validateBaseURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("baseurl is required")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid baseurl")
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("baseurl must use HTTP or HTTPS")
	}

	if u.Hostname() == "" {
		return fmt.Errorf("baseurl must contain a hostname")
	}

	if u.User != nil {
		return fmt.Errorf("baseurl cannot contain credentials")
	}

	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf(
			"baseurl cannot contain a query or fragment",
		)
	}

	return nil
}

func (c *compilation) compileStartupString(
	expr *dsl.Expression,
) (string, error) {
	value, err := c.compileExpression(expr)
	if err != nil {
		return "", err
	}

	if !IsStatic(value) {
		return "", fmt.Errorf("expected a compile-time string")
	}

	resolved, err := Eval(StartupContext(), value)
	if err != nil {
		return "", err
	}

	return AsString(resolved)
}

func (c *compilation) resolveEnv(name string) (string, error) {
	value, exists := c.compiler.lookupEnv(name)

	if !exists {
		return "", fmt.Errorf(
			"environment variable %q is not set", name,
		)
	}

	return value, nil
}

func (c *compilation) resolveModel(name string) (routing.Model, error) {
	symbol, exists := c.symbols.Models[name]

	if !exists {
		return nil, fmt.Errorf("undefined model %q", name)
	}

	switch symbol.State {
	case StateResolved:
		return symbol.Instance, nil

	case StateResolving:
		return nil, c.circularDependency(name)
	}

	symbol.State = StateResolving
	c.resolutionStack = append(c.resolutionStack, name)

	prevLimitPublic := c.limitPublicModel
	prevLimitPath := c.limitPath
	if symbol.Declaration.Public {
		c.limitPublicModel = name
		c.limitPath = nil
	}

	defer func() {
		c.limitPublicModel = prevLimitPublic
		c.limitPath = prevLimitPath
		c.resolutionStack = c.resolutionStack[:len(c.resolutionStack)-1]

		if symbol.State != StateResolved {
			symbol.State = StateUnresolved
		}
	}()

	value, err := c.compileExpression(symbol.Declaration.Expr)
	if err != nil {
		return nil, fmt.Errorf("model %q: %w", name, err)
	}

	modelValue, err := materializeModel(value)
	if err != nil {
		return nil, fmt.Errorf("model %q: %w", name, err)
	}

	model, err := AsModel(modelValue)
	if err != nil {
		return nil, fmt.Errorf("model %q: %w", name, err)
	}

	if model == nil {
		return nil, fmt.Errorf("model %q compiled to nil", name)
	}

	symbol.Instance = model
	symbol.State = StateResolved

	return model, nil
}

func (c *compilation) circularDependency(name string) error {
	start := 0

	for i, entry := range c.resolutionStack {
		if entry == name {
			start = i
			break
		}
	}

	cycle := append(
		append([]string(nil), c.resolutionStack[start:]...),
		name,
	)

	return fmt.Errorf(
		"circular model dependency: %s",
		strings.Join(cycle, " -> "),
	)
}

func (c *compilation) compileExpression(
	expr *dsl.Expression,
) (Value, error) {
	value, err := c.compileExpressionValue(expr)
	if err != nil {
		return nil, err
	}

	if value.Type() == TypeModel {
		return materializeModel(value)
	}

	return value, nil
}

func (c *compilation) compileExpressionValue(
	expr *dsl.Expression,
) (Value, error) {
	if expr == nil {
		return nil, fmt.Errorf("missing expression")
	}

	switch {
	case expr.Map != nil:
		return c.compileMap(expr.Map)

	case expr.Call != nil:
		return c.compileCall(expr.Call)

	case expr.Upstream != nil:
		return c.compileUpstreamRef(expr.Upstream)

	case expr.Ref != nil:
		model, err := c.resolveModel(*expr.Ref)
		if err != nil {
			return nil, err
		}

		return ModelValue{Model: model}, nil

	case expr.Env != nil:
		value, err := c.resolveEnv(expr.Env.Name)
		if err != nil {
			return nil, err
		}

		return StringValue(value), nil

	case expr.Request != nil:
		return compileRequestField(expr.Request.Field)

	case expr.Duration != nil:
		duration, err := time.ParseDuration(*expr.Duration)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid duration %q: %w",
				*expr.Duration, err,
			)
		}

		return DurationValue(duration), nil

	case expr.String != nil:
		return StringValue(*expr.String), nil

	case expr.Number != nil:
		return NumberValue(*expr.Number), nil

	case expr.Bool != nil:
		return BoolValue(*expr.Bool == "true"), nil

	default:
		return nil, fmt.Errorf("invalid expression")
	}
}

func compileRequestField(name string) (Value, error) {
	switch name {
	case "endpoint":
		return requestField{name: name}, nil
	default:
		return nil, fmt.Errorf("unknown request field %q", name)
	}
}

func (c *compilation) compileMap(m *dsl.Map) (Value, error) {
	entries := make(MapValue, len(m.Entries))

	for _, entry := range m.Entries {
		if entry == nil {
			return nil, fmt.Errorf("nil map entry")
		}

		if _, exists := entries[entry.Key]; exists {
			return nil, fmt.Errorf("duplicate map key %q", entry.Key)
		}

		value, err := c.compileExpression(entry.Value)
		if err != nil {
			return nil, fmt.Errorf("map key %q: %w", entry.Key, err)
		}

		entries[entry.Key] = value
	}

	return entries, nil
}

func (c *compilation) compileCall(call *dsl.FunctionCall) (Value, error) {
	function, exists := c.compiler.registry.Lookup(call.Name)

	if !exists {
		return nil, fmt.Errorf("undefined function %q", call.Name)
	}

	if err := function.ValidateArity(len(call.Args)); err != nil {
		return nil, err
	}

	args := make([]Value, 0, len(call.Args))

	for i, arg := range call.Args {
		var value Value
		var err error
		if function.ModelArgument(i) {
			value, err = c.compileModelSubtree(i, arg)
		} else {
			value, err = c.compileExpression(arg)
		}
		if err != nil {
			return nil, fmt.Errorf(
				"%s, argument %d: %w",
				call.Name, i+1, err,
			)
		}

		args = append(args, value)
	}

	return c.compiler.registry.Invoke(call.Name, args)
}

func (c *compilation) compileModelSubtree(argIndex int, expr *dsl.Expression) (Value, error) {
	c.limitPath = append(c.limitPath, argIndex)
	defer func() { c.limitPath = c.limitPath[:len(c.limitPath)-1] }()
	return c.compileExpression(expr)
}

func (c *compilation) currentLimitPath() string {
	if len(c.limitPath) == 0 {
		return "0"
	}
	parts := make([]string, len(c.limitPath))
	for i, n := range c.limitPath {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ".")
}

func (c *compilation) compileUpstreamRef(
	ref *dsl.UpstreamRef,
) (Value, error) {
	symbol, exists := c.symbols.Upstreams[ref.Upstream]

	if !exists {
		return nil, fmt.Errorf(
			"undefined upstream %q", ref.Upstream,
		)
	}

	if ref.Model == "" {
		return nil, fmt.Errorf("upstream model name cannot be empty")
	}

	key := upstreamModelKey{
		Upstream: ref.Upstream,
		Model:    ref.Model,
	}

	// Intern identical upstream/model references.
	if model, exists := c.upstreamModels[key]; exists {
		return ModelValue{Model: model}, nil
	}

	model, err := c.compiler.upstreamFactory(
		symbol.Config,
		ref.Model,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"%s[%s]: %w",
			ref.Upstream, ref.Model, err,
		)
	}

	if model == nil {
		return nil, fmt.Errorf(
			"%s[%s]: upstream factory returned nil",
			ref.Upstream, ref.Model,
		)
	}

	c.upstreamModels[key] = model

	return ModelValue{Model: model}, nil
}

func (c *compilation) program() *Program {
	program := &Program{
		Upstreams:    make(map[string]UpstreamConfig),
		Models:       make(map[string]routing.Model),
		PublicModels: make(map[string]routing.Model),
	}

	for name, symbol := range c.symbols.Upstreams {
		program.Upstreams[name] = symbol.Config
	}

	for name, symbol := range c.symbols.Models {
		program.Models[name] = symbol.Instance

		if symbol.Declaration.Public {
			program.PublicModels[name] = symbol.Instance
		}
	}

	return program
}
