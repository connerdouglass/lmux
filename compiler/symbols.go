package compiler

import (
	"fmt"

	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/routing"
)

type ResolutionState uint8

const (
	StateUnresolved ResolutionState = iota
	StateResolving
	StateResolved
)

type UpstreamConfig struct {
	Name    string
	BaseURL string
	APIKey  string
}

type UpstreamSymbol struct {
	Declaration *dsl.UpstreamDecl
	Config      UpstreamConfig
}

type ModelSymbol struct {
	Declaration *dsl.ModelDecl
	State       ResolutionState
	Instance    routing.Model
}

type Symbols struct {
	Upstreams map[string]*UpstreamSymbol
	Models    map[string]*ModelSymbol

	upstreamOrder []string
	modelOrder    []string
}

func NewSymbols() *Symbols {
	return &Symbols{
		Upstreams: make(map[string]*UpstreamSymbol),
		Models:    make(map[string]*ModelSymbol),
	}
}

func (s *Symbols) DeclareUpstream(decl *dsl.UpstreamDecl) error {
	if _, exists := s.Upstreams[decl.Name]; exists {
		return fmt.Errorf("duplicate upstream declaration %q", decl.Name)
	}

	s.Upstreams[decl.Name] = &UpstreamSymbol{
		Declaration: decl,
	}

	s.upstreamOrder = append(s.upstreamOrder, decl.Name)
	return nil
}

func (s *Symbols) DeclareModel(decl *dsl.ModelDecl) error {
	if _, exists := s.Models[decl.Name]; exists {
		return fmt.Errorf("duplicate model declaration %q", decl.Name)
	}

	s.Models[decl.Name] = &ModelSymbol{
		Declaration: decl,
		State:       StateUnresolved,
	}

	s.modelOrder = append(s.modelOrder, decl.Name)
	return nil
}
