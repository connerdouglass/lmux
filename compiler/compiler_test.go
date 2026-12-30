package compiler

import (
	"strings"
	"testing"

	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/routing"
)

// Embedding the interface lets us construct a test model
// without depending on its eventual invocation signature.
// These tests never invoke inference.
type stubModel struct {
	routing.Model

	upstream string
	name     string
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
