package dsl

import (
	"fmt"
	"strings"

	"github.com/alecthomas/participle/v2/lexer"
)

var upstreamRefTokenTypes struct {
	ident      lexer.TokenType
	string     lexer.TokenType
	whitespace lexer.TokenType
	comment    lexer.TokenType
}

func init() {
	symbols := configLexer.Symbols()
	upstreamRefTokenTypes.ident = symbols["Ident"]
	upstreamRefTokenTypes.string = symbols["String"]
	upstreamRefTokenTypes.whitespace = symbols["Whitespace"]
	upstreamRefTokenTypes.comment = symbols["Comment"]
}

func validateUpstreamModelQuotes(filename, source string) error {
	lex, err := configLexer.Lex(filename, strings.NewReader(source))
	if err != nil {
		return err
	}

	var tokens []lexer.Token
	for {
		tok, err := lex.Next()
		if err != nil {
			if quoteErr := upstreamQuoteError(source, tokens); quoteErr != nil {
				return quoteErr
			}
			return err
		}
		if tok.EOF() {
			break
		}
		if tok.Type == upstreamRefTokenTypes.whitespace ||
			tok.Type == upstreamRefTokenTypes.comment {
			continue
		}
		tokens = append(tokens, tok)
	}

	return upstreamQuoteError(source, tokens)
}

func upstreamQuoteError(source string, tokens []lexer.Token) error {
	for i := 0; i < len(tokens); i++ {
		if tokens[i].Type != upstreamRefTokenTypes.ident {
			continue
		}
		if i+1 >= len(tokens) || tokens[i+1].Value != "[" {
			continue
		}
		openBracket := tokens[i+1]
		if i+2 < len(tokens) && tokens[i+2].Type == upstreamRefTokenTypes.string {
			continue
		}

		upstream := tokens[i].Value
		modelName, pos := modelNameInsideBrackets(source, openBracket.Pos)
		return fmt.Errorf(
			"%s: upstream model name must be quoted; use %s[\"%s\"] instead of %s[%s]",
			pos.String(),
			upstream,
			modelName,
			upstream,
			modelName,
		)
	}
	return nil
}

func modelNameInsideBrackets(source string, openBracketPos lexer.Position) (string, lexer.Position) {
	start := openBracketPos.Offset + len("[")
	end := start
	for end < len(source) && source[end] != ']' {
		end++
	}

	pos := openBracketPos
	pos.Column++
	pos.Offset = start
	return source[start:end], pos
}
