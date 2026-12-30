package dsl

import (
	"io"
	"os"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

var configLexer = lexer.MustSimple([]lexer.SimpleRule{
	{Name: "Comment", Pattern: `//[^\n]*|#[^\n]*`},
	{Name: "Whitespace", Pattern: `\s+`},
	{Name: "String", Pattern: `"(?:\\.|[^"\\])*"`},
	{Name: "Duration", Pattern: `\d+(?:ms|s|m|h)\b`},
	{Name: "Number", Pattern: `\d+(?:\.\d+)?`},
	{Name: "Bool", Pattern: `\b(?:true|false)\b`},
	{Name: "Ident", Pattern: `[a-zA-Z_][a-zA-Z0-9_-]*`},
	{Name: "Punct", Pattern: `=>|[{}\[\](),.=]`},
})

var parser = participle.MustBuild[Config](
	participle.Lexer(configLexer),
	participle.Elide("Whitespace", "Comment"),
	participle.Unquote("String"),
	participle.UseLookahead(3),
)

func ParseConfig(reader io.Reader) (*Config, error) {
	return parser.Parse("", reader)
}

func ParseConfigFile(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return parser.Parse(path, file)
}
