package dsl

import (
	"strings"
	"testing"
)

func TestParseMap(t *testing.T) {
	config, err := ParseConfig(strings.NewReader(`
		model routes = {
			"key" => "value",
			"another" => 1.5,
		}
	`))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if len(config.Declarations) != 1 {
		t.Fatalf("expected one declaration, got %d", len(config.Declarations))
	}

	expr := config.Declarations[0].Model.Expr
	if expr.Map == nil {
		t.Fatal("expected map expression")
	}

	if len(expr.Map.Entries) != 2 {
		t.Fatalf("expected two map entries, got %d", len(expr.Map.Entries))
	}

	if expr.Map.Entries[0].Key != "key" {
		t.Fatalf("expected first key %q, got %q", "key", expr.Map.Entries[0].Key)
	}

	if expr.Map.Entries[0].Value.String == nil || *expr.Map.Entries[0].Value.String != "value" {
		t.Fatal("expected first value to be the string \"value\"")
	}

	if expr.Map.Entries[1].Key != "another" {
		t.Fatalf("expected second key %q, got %q", "another", expr.Map.Entries[1].Key)
	}

	if expr.Map.Entries[1].Value.Number == nil || *expr.Map.Entries[1].Value.Number != 1.5 {
		t.Fatal("expected second value to be 1.5")
	}
}

func TestParseEmptyMap(t *testing.T) {
	config, err := ParseConfig(strings.NewReader(`model empty = {}`))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	expr := config.Declarations[0].Model.Expr
	if expr.Map == nil {
		t.Fatal("expected map expression")
	}

	if len(expr.Map.Entries) != 0 {
		t.Fatalf("expected empty map, got %d entries", len(expr.Map.Entries))
	}
}

func TestParseBool(t *testing.T) {
	config, err := ParseConfig(strings.NewReader(`
		model yes = true
		model no = false
	`))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if config.Declarations[0].Model.Expr.Bool == nil || *config.Declarations[0].Model.Expr.Bool != "true" {
		t.Fatal("expected true literal")
	}

	if config.Declarations[1].Model.Expr.Bool == nil || *config.Declarations[1].Model.Expr.Bool != "false" {
		t.Fatal("expected false literal")
	}
}

func TestParseRequestField(t *testing.T) {
	config, err := ParseConfig(strings.NewReader(`
		model endpoint = request.endpoint
	`))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	ref := config.Declarations[0].Model.Expr.Request
	if ref == nil || ref.Field != "endpoint" {
		t.Fatal("expected request.endpoint")
	}
}

func TestParseMapRejectsUnquotedKeys(t *testing.T) {
	_, err := ParseConfig(strings.NewReader(`
		model routes = {
			key => "value",
		}
	`))
	if err == nil {
		t.Fatal("expected parse error for unquoted map key")
	}
}

func TestParseUpstreamModelRequiresQuotes(t *testing.T) {
	config, err := ParseConfig(strings.NewReader(`model local = ollama["qwen3.5"]`))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	ref := config.Declarations[0].Model.Expr.Upstream
	if ref == nil || ref.Upstream != "ollama" || ref.Model != "qwen3.5" {
		t.Fatalf("expected quoted upstream ref, got %#v", ref)
	}
}

func TestParseUpstreamModelRejectsUnquotedName(t *testing.T) {
	_, err := ParseConfig(strings.NewReader(`model local = ollama[some-model]`))
	if err == nil {
		t.Fatal("expected parse error for unquoted upstream model name")
	}
	want := `use ollama["some-model"] instead of ollama[some-model]`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %v", want, err)
	}
}

func TestParseUpstreamModelRejectsUnquotedSpecialName(t *testing.T) {
	_, err := ParseConfig(strings.NewReader(`model local = ollama[qwen2.5:7b]`))
	if err == nil {
		t.Fatal("expected parse error for unquoted upstream model name with special characters")
	}
	want := `use ollama["qwen2.5:7b"] instead of ollama[qwen2.5:7b]`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %v", want, err)
	}
}
