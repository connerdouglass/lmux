package main

import (
	"fmt"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/upstream"
)

type ValidateCmd struct {
	Config string `name:"config" help:"The configuration file to use" default:"lmux.conf" env:"LMUX_CONFIG"`
}

func (c *ValidateCmd) Run() error {
	config, err := dsl.ParseConfigFile(c.Config)
	if err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}

	// Track the environment variables that are used
	var usedEnvVars []string

	// Create the compiler
	compiler, err := compiler.New(compiler.Options{
		UpstreamFactory: upstream.NewOpenAIModel,
		LookupEnv: func(name string) (string, bool) {
			usedEnvVars = append(usedEnvVars, name)
			return "", true
		},
	})
	if err != nil {
		return fmt.Errorf("new compiler: %w", err)
	}

	// Compile the program
	_, err = compiler.Compile(config)
	if err != nil {
		return fmt.Errorf("compile program: %w", err)
	}

	fmt.Println("Configuration file is valid.")
	fmt.Println("Environment variables required:")
	for _, envVar := range usedEnvVars {
		fmt.Printf("  - %s\n", envVar)
	}

	return nil
}
