package dsl

type Config struct {
	Declarations []*Declaration `parser:"@@*"`
}

type Declaration struct {
	Upstream *UpstreamDecl `parser:"  @@"`
	Model    *ModelDecl    `parser:"| @@"`
}

type UpstreamDecl struct {
	Name   string        `parser:"'upstream' @Ident '{'"`
	Fields []*Assignment `parser:"@@* '}'"`
}

type Assignment struct {
	Name  string      `parser:"@Ident '='"`
	Value *Expression `parser:"@@"`
}

type ModelDecl struct {
	Public bool        `parser:"@'public'?"`
	Name   string      `parser:"'model' @Ident '='"`
	Expr   *Expression `parser:"@@"`
}

type Expression struct {
	Call     *FunctionCall `parser:"  @@"`
	Upstream *UpstreamRef  `parser:"| @@"`
	Env      *EnvRef       `parser:"| @@"`
	Duration *string       `parser:"| @Duration"`
	String   *string       `parser:"| @String"`
	Number   *float64      `parser:"| @Number"`
	Ref      *string       `parser:"| @Ident"`
}

type FunctionCall struct {
	Name string        `parser:"@Ident '('"`
	Args []*Expression `parser:"(@@ (',' @@)* ','?)? ')'"`
}

type UpstreamRef struct {
	Upstream string `parser:"@Ident '['"`
	Model    string `parser:"@(Ident | String) ']'"`
}

type EnvRef struct {
	Name string `parser:"'env' '.' @Ident"`
}
