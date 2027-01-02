package compiler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/routing"
)

type stubModel struct {
	routing.Model

	upstream string
	name     string
	invoked  bool
}

func (m *stubModel) Label() string { return m.name }

func (m *stubModel) Startup(context.Context) error { return nil }

func (m *stubModel) Ping(context.Context) (bool, error) { return true, nil }

func (m *stubModel) Loaded(context.Context) (bool, error) { return true, nil }

func (m *stubModel) Invoke(*http.Request) (*http.Response, error) {
	m.invoked = true
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{}`)),
	}, nil
}

func parseSource(t *testing.T, source string) *dsl.Config {
	t.Helper()

	config, err := dsl.ParseConfig(strings.NewReader(source))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	return config
}

func newTestCompiler(t *testing.T) *Compiler {
	t.Helper()

	compiler, err := New(Options{
		UpstreamFactory: func(
			upstream UpstreamConfig,
			name string,
		) (routing.Model, error) {
			return &stubModel{
				upstream: upstream.Name,
				name:     name,
			}, nil
		},

		LookupEnv: func(name string) (string, bool) {
			if name == "TEST_API_KEY" {
				return "test-secret", true
			}

			return "", false
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	return compiler
}

func TestCompile(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		upstream cloud {
			baseurl = "https://api.example.com"
			apikey = env.TEST_API_KEY
		}

		model local = ollama["qwen3.5"]
		model remote = cloud["gpt-example"]

		public model engineer = priority(local, remote)
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if len(program.Upstreams) != 2 {
		t.Fatal("expected two upstreams")
	}

	if len(program.Models) != 3 {
		t.Fatal("expected three models")
	}

	if len(program.PublicModels) != 1 {
		t.Fatal("expected one public model")
	}

	if _, exists := program.PublicModels["engineer"]; !exists {
		t.Fatal("engineer should be public")
	}

	if program.Upstreams["cloud"].APIKey != "test-secret" {
		t.Fatal("environment variable was not resolved")
	}
}

func TestForwardReference(t *testing.T) {
	config := parseSource(t, `
		public model engineer = local

		model local = ollama["qwen3.5"]

		upstream ollama {
			baseurl = "http://localhost:11434"
		}
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if program.Models["engineer"] != program.Models["local"] {
		t.Fatal("named references must share runtime instances")
	}
}

func TestUpstreamInterning(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		model first = ollama["qwen3.5"]
		model second = ollama["qwen3.5"]
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if program.Models["first"] != program.Models["second"] {
		t.Fatal("identical upstream references must be interned")
	}
}

func TestCompilationErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "undefined model",
			source: `
				public model a = missing
			`,
			want: `undefined model "missing"`,
		},
		{
			name: "undefined upstream",
			source: `
				public model a = missing["test"]
			`,
			want: `undefined upstream "missing"`,
		},
		{
			name: "undefined function",
			source: `
				public model a = nonexistent()
			`,
			want: `undefined function "nonexistent"`,
		},
		{
			name: "circular dependency",
			source: `
				model a = b
				model b = c
				model c = a
			`,
			want: "a -> b -> c -> a",
		},
		{
			name: "self reference",
			source: `
				model a = a
			`,
			want: "a -> a",
		},
		{
			name: "duplicate model",
			source: `
				model a = b
				model a = c
			`,
			want: `duplicate model declaration "a"`,
		},
		{
			name: "empty combinator",
			source: `
				public model a = priority()
			`,
			want: "requires at least 1 arguments",
		},
		{
			name: "incorrect argument type",
			source: `
				public model a = priority("hello")
			`,
			want: "expected model, got string",
		},
		{
			name: "incorrect model type",
			source: `
				public model a = "hello"
			`,
			want: "expected model, got string",
		},
		{
			name: "missing environment variable",
			source: `
				upstream cloud {
					baseurl = "https://api.example.com"
					apikey = env.MISSING_KEY
				}
			`,
			want: `environment variable "MISSING_KEY" is not set`,
		},
		{
			name: "invalid upstream URL",
			source: `
				upstream cloud {
					baseurl = "ftp://example.com"
				}
			`,
			want: "baseurl must use HTTP or HTTPS",
		},
		{
			name: "missing baseurl",
			source: `
				upstream cloud {
					apikey = ""
				}
			`,
			want: "baseurl is required",
		},
		{
			name: "unknown upstream field",
			source: `
				upstream cloud {
					baseurl = "https://api.example.com"
					unknown = "value"
				}
			`,
			want: `unknown field "unknown"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := parseSource(t, test.source)

			_, err := newTestCompiler(t).Compile(config)

			if err == nil {
				t.Fatal("expected compilation error")
			}

			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf(
					"expected error containing %q, got %q",
					test.want, err.Error(),
				)
			}
		})
	}
}

func TestCompileMap(t *testing.T) {
	var captured Value

	registry := NewRegistry()
	if err := RegisterBuiltins(registry); err != nil {
		t.Fatal(err)
	}

	if err := registry.Register(Function{
		Name: "capture",
		Params: []Parameter{
			{Name: "value", Type: TypeMap},
		},
		Returns: TypeModel,
		Compile: func(args []Value) (Value, error) {
			captured = args[0]
			return ModelValue{Model: &stubModel{}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	compiler, err := New(Options{
		Registry: registry,
		UpstreamFactory: func(
			upstream UpstreamConfig,
			name string,
		) (routing.Model, error) {
			return &stubModel{
				upstream: upstream.Name,
				name:     name,
			}, nil
		},
		LookupEnv: func(name string) (string, bool) {
			if name == "TEST_API_KEY" {
				return "test-secret", true
			}

			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		model local = ollama["qwen3.5"]

		model routes = capture({
			"label" => "primary",
			"weight" => 1.5,
			"timeout" => 10s,
			"secret" => env.TEST_API_KEY,
			"model" => local,
			"nested" => {
				"inner" => "value",
			},
		})
	`)

	if _, err := compiler.Compile(config); err != nil {
		t.Fatal(err)
	}

	entries, err := AsMap(captured)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 6 {
		t.Fatalf("expected 6 map entries, got %d", len(entries))
	}

	label, err := AsString(entries["label"])
	if err != nil {
		t.Fatal(err)
	}
	if label != "primary" {
		t.Fatalf("expected label %q, got %q", "primary", label)
	}

	weight, err := AsNumber(entries["weight"])
	if err != nil {
		t.Fatal(err)
	}
	if weight != 1.5 {
		t.Fatalf("expected weight 1.5, got %v", weight)
	}

	timeout, err := AsDuration(entries["timeout"])
	if err != nil {
		t.Fatal(err)
	}
	if timeout.String() != "10s" {
		t.Fatalf("expected timeout 10s, got %s", timeout)
	}

	secret, err := AsString(entries["secret"])
	if err != nil {
		t.Fatal(err)
	}
	if secret != "test-secret" {
		t.Fatalf("expected resolved environment value, got %q", secret)
	}

	if _, err := AsModel(entries["model"]); err != nil {
		t.Fatal(err)
	}

	nested, err := AsMap(entries["nested"])
	if err != nil {
		t.Fatal(err)
	}

	inner, err := AsString(nested["inner"])
	if err != nil {
		t.Fatal(err)
	}
	if inner != "value" {
		t.Fatalf("expected nested value %q, got %q", "value", inner)
	}
}

func TestCompileEmptyMap(t *testing.T) {
	var captured Value

	registry := NewRegistry()
	if err := registry.Register(Function{
		Name: "capture",
		Params: []Parameter{
			{Name: "value", Type: TypeMap},
		},
		Returns: TypeModel,
		Compile: func(args []Value) (Value, error) {
			captured = args[0]
			return ModelValue{Model: &stubModel{}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	compiler, err := New(Options{
		Registry: registry,
		UpstreamFactory: func(
			upstream UpstreamConfig,
			name string,
		) (routing.Model, error) {
			return &stubModel{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	config := parseSource(t, `model empty = capture({})`)
	if _, err := compiler.Compile(config); err != nil {
		t.Fatal(err)
	}

	entries, err := AsMap(captured)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatalf("expected empty map, got %d entries", len(entries))
	}
}

func TestCompileIf(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		model local = ollama["qwen3.5"]
		model remote = ollama["gpt-example"]

		public model primary = if(true, local, remote)
		public model fallback = if(false, local, remote)
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if program.Models["primary"] != program.Models["local"] {
		t.Fatal("if(true, ...) must return the then branch")
	}

	if program.Models["fallback"] != program.Models["remote"] {
		t.Fatal("if(false, ...) must return the else branch")
	}
}

func TestCompileIfNonModelValues(t *testing.T) {
	var captured Value

	registry := NewRegistry()
	if err := RegisterBuiltins(registry); err != nil {
		t.Fatal(err)
	}

	if err := registry.Register(Function{
		Name: "capture",
		Params: []Parameter{
			{Name: "value", Type: TypeString},
		},
		Returns: TypeModel,
		Compile: func(args []Value) (Value, error) {
			captured = args[0]
			return ModelValue{Model: &stubModel{}}, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	compiler, err := New(Options{
		Registry: registry,
		UpstreamFactory: func(
			upstream UpstreamConfig,
			name string,
		) (routing.Model, error) {
			return &stubModel{}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	config := parseSource(t, `model chosen = capture(if(false, "then", "else"))`)
	if _, err := compiler.Compile(config); err != nil {
		t.Fatal(err)
	}

	value, err := AsString(captured)
	if err != nil {
		t.Fatal(err)
	}
	if value != "else" {
		t.Fatalf("expected %q, got %q", "else", value)
	}
}

func TestIfCompilationErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "non-bool condition",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = if("yes", ollama["qwen3.5"], ollama["gpt-example"])
			`,
			want: "expected bool, got string",
		},
		{
			name: "mismatched branch types",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = if(true, ollama["qwen3.5"], "fallback")
			`,
			want: "expected model, got string",
		},
		{
			name: "if returning non-model",
			source: `
				public model a = if(true, "one", "two")
			`,
			want: "expected model, got string",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := parseSource(t, test.source)

			_, err := newTestCompiler(t).Compile(config)

			if err == nil {
				t.Fatal("expected compilation error")
			}

			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf(
					"expected error containing %q, got %q",
					test.want, err.Error(),
				)
			}
		})
	}
}

func TestMapCompilationErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "map used as model",
			source: `
				public model a = {
					"key" => "value",
				}
			`,
			want: "expected model, got map",
		},
		{
			name: "duplicate map key",
			source: `
				model a = priority({
					"key" => "one",
					"key" => "two",
				})
			`,
			want: `duplicate map key "key"`,
		},
		{
			name: "map passed where model expected",
			source: `
				public model a = priority({
					"key" => "value",
				})
			`,
			want: "expected model, got map",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := parseSource(t, test.source)

			_, err := newTestCompiler(t).Compile(config)

			if err == nil {
				t.Fatal("expected compilation error")
			}

			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf(
					"expected error containing %q, got %q",
					test.want, err.Error(),
				)
			}
		})
	}
}

func TestCompileOverride(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		public model precise = override(
			ollama["qwen3.5"],
			{
				"temperature" => 0.2,
				"stream" => false,
				"user" => "lmux",
				"metadata" => {
					"source" => "config",
				},
			},
		)
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if _, exists := program.PublicModels["precise"]; !exists {
		t.Fatal("expected override model to compile")
	}
}

func TestOverrideCompilationErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "override requires a model",
			source: `
				public model a = override("nope", {})
			`,
			want: "expected model, got string",
		},
		{
			name: "override requires a map",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = override(ollama["qwen3.5"], "nope")
			`,
			want: "expected map, got string",
		},
		{
			name: "override rejects duration values",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = override(ollama["qwen3.5"], {
					"timeout" => 10s,
				})
			`,
			want: "cannot use duration in a request override",
		},
		{
			name: "override rejects model values",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = override(ollama["qwen3.5"], {
					"fallback" => ollama["qwen3.5"],
				})
			`,
			want: "cannot use model in a request override",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := parseSource(t, test.source)

			_, err := newTestCompiler(t).Compile(config)

			if err == nil {
				t.Fatal("expected compilation error")
			}

			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf(
					"expected error containing %q, got %q",
					test.want, err.Error(),
				)
			}
		})
	}
}

func TestCompileClassify(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		model classifier = ollama["tiny"]
		model junior = ollama["small"]
		model senior = ollama["large"]

		public model assistant = classify(
			classifier,
			{
				"routine administrative tasks" => junior,
				"software development" => senior,
			},
			senior,
		)
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if _, exists := program.PublicModels["assistant"]; !exists {
		t.Fatal("expected classify model to compile")
	}
}

func TestCompileLoaded(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		public model local = loaded(
			ollama["qwen3.5"],
			ollama["llama3"],
		)
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if _, exists := program.PublicModels["local"]; !exists {
		t.Fatal("expected loaded model to compile")
	}
}

func TestStaticMatchFold(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		model chat = ollama["chat"]
		model responses = ollama["responses"]

		public model routed = match("/v1/chat/completions", {
			"/v1/chat/completions" => chat,
			"/v1/responses" => responses,
		})
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if program.Models["routed"] != program.Models["chat"] {
		t.Fatal("static match must fold to the selected model")
	}
}

func TestDynamicMatchSelectsModel(t *testing.T) {
	models := map[string]*stubModel{}

	compiler, err := New(Options{
		UpstreamFactory: func(
			upstream UpstreamConfig,
			name string,
		) (routing.Model, error) {
			model := &stubModel{
				upstream: upstream.Name,
				name:     name,
			}
			models[name] = model
			return model, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		public model routed = match(request.endpoint, {
			"/v1/chat/completions" => ollama["chat"],
			"/v1/responses" => ollama["responses"],
		})
	`)

	program, err := compiler.Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/responses", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := program.PublicModels["routed"].Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	if models["chat"].invoked {
		t.Fatal("chat model should not have been invoked")
	}
	if !models["responses"].invoked {
		t.Fatal("responses model should have been invoked")
	}
}

func TestDynamicIfSelectsModel(t *testing.T) {
	models := map[string]*stubModel{}

	compiler, err := New(Options{
		UpstreamFactory: func(
			upstream UpstreamConfig,
			name string,
		) (routing.Model, error) {
			model := &stubModel{
				upstream: upstream.Name,
				name:     name,
			}
			models[name] = model
			return model, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		public model routed = if(
			eq(request.endpoint, "/v1/responses"),
			ollama["responses"],
			ollama["chat"],
		)
	`)

	program, err := compiler.Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if err != nil {
		t.Fatal(err)
	}

	res, err := program.PublicModels["routed"].Invoke(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	if !models["chat"].invoked {
		t.Fatal("chat model should have been invoked")
	}
	if models["responses"].invoked {
		t.Fatal("responses model should not have been invoked")
	}
}

func TestLimitCompileRejectsInvalidConcurrency(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "zero",
			source: `
				upstream ollama { baseurl = "http://localhost:11434" }
				public model a = limit(ollama["chat"], 0)
			`,
			want: "positive whole number",
		},
		{
			name: "fractional",
			source: `
				upstream ollama { baseurl = "http://localhost:11434" }
				public model a = limit(ollama["chat"], 1.5)
			`,
			want: "positive whole number",
		},
		{
			name: "overflow",
			source: `
				upstream ollama { baseurl = "http://localhost:11434" }
				public model a = limit(ollama["chat"], 9223372036854775808)
			`,
			want: "positive whole number",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := parseSource(t, test.source)
			_, err := newTestCompiler(t).Compile(config)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %q", err.Error())
			}
		})
	}
}

func TestLimitCompileAcceptsAboveInt32(t *testing.T) {
	config := parseSource(t, `
		upstream ollama { baseurl = "http://localhost:11434" }
		public model a = limit(ollama["chat"], 4294967296)
	`)
	if _, err := newTestCompiler(t).Compile(config); err != nil {
		t.Fatalf("limit above int32 should compile: %v", err)
	}
}

func TestNamedLimitModelIsShared(t *testing.T) {
	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		model capped = limit(ollama["chat"], 1)
		public model first = capped
		public model second = capped
	`)

	program, err := newTestCompiler(t).Compile(config)
	if err != nil {
		t.Fatal(err)
	}

	if program.Models["first"] != program.Models["second"] {
		t.Fatal("references to a named limit model must share one instance")
	}
	if program.Models["first"] != program.Models["capped"] {
		t.Fatal("public aliases must reference the capped model instance")
	}
}

func TestRuntimeCompilationErrors(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "request field unavailable at startup",
			source: `
				upstream cloud {
					baseurl = request.endpoint
				}
			`,
			want: "expected a compile-time string",
		},
		{
			name: "unknown request field",
			source: `
				public model a = match(request.method, {
					"/v1/chat/completions" => a,
				})
			`,
			want: `unknown request field "method"`,
		},
		{
			name: "match requires uniform case types",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = match(request.endpoint, {
					"/v1/chat/completions" => ollama["chat"],
					"/v1/responses" => "nope",
				})
			`,
			want: "expected model, got string",
		},
		{
			name: "static match missing key",
			source: `
				upstream ollama {
					baseurl = "http://localhost:11434"
				}

				public model a = match("/missing", {
					"/v1/chat/completions" => ollama["chat"],
				})
			`,
			want: `no match for "/missing"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := parseSource(t, test.source)

			_, err := newTestCompiler(t).Compile(config)

			if err == nil {
				t.Fatal("expected compilation error")
			}

			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf(
					"expected error containing %q, got %q",
					test.want, err.Error(),
				)
			}
		})
	}
}

func TestCompileEqRejectsMapValues(t *testing.T) {
	_, err := compileEq([]Value{
		MapValue{"a": NumberValue(1)},
		MapValue{"a": NumberValue(1)},
	})
	if err == nil {
		t.Fatal("expected error for map equality")
	}
	if !strings.Contains(err.Error(), "eq is not supported for map") {
		t.Fatalf("got %q", err.Error())
	}

	config := parseSource(t, `
		upstream ollama {
			baseurl = "http://localhost:11434"
		}

		public model a = if(
			eq({"a" => 1}, {"a" => 1}),
			ollama["chat"],
			ollama["chat"],
		)
	`)
	if _, err := newTestCompiler(t).Compile(config); err == nil {
		t.Fatal("expected compilation error for map equality")
	} else if !strings.Contains(err.Error(), "eq is not supported for map") {
		t.Fatalf("got %q", err.Error())
	}
}

func TestCompileEqSupportedTypes(t *testing.T) {
	tests := []struct {
		name string
		a    Value
		b    Value
		want bool
	}{
		{"string equal", StringValue("x"), StringValue("x"), true},
		{"string unequal", StringValue("x"), StringValue("y"), false},
		{"number equal", NumberValue(1), NumberValue(1), true},
		{"number unequal", NumberValue(1), NumberValue(2), false},
		{"duration equal", DurationValue(1), DurationValue(1), true},
		{"duration unequal", DurationValue(1), DurationValue(2), false},
		{"bool equal", BoolValue(true), BoolValue(true), true},
		{"bool unequal", BoolValue(true), BoolValue(false), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := compileEq([]Value{test.a, test.b})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != BoolValue(test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}
