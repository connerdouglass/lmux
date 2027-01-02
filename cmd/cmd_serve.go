package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/signal"
	"sort"
	"syscall"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/server"
	"github.com/connerdouglass/lmux/upstream"
)

type ServeCmd struct {
	Address        string `name:"addr" help:"The address to bind to" default:":9991" env:"LMUX_ADDRESS"`
	MetricsAddress string `name:"metrics-addr" help:"The address to bind the metrics server to" default:":9992" env:"LMUX_METRICS_ADDRESS"`
	MaxBodyBytes   int64  `name:"max-body-bytes" help:"Maximum request body size in bytes" default:"10485760" env:"LMUX_MAX_BODY_BYTES"`
}

func (c *ServeCmd) Run() error {
	// Create the root context
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Parse the configuration file
	config, err := dsl.ParseConfigFile(cli.Config)
	if err != nil {
		return fmt.Errorf("parse config file: %w", err)
	}

	// Create the compiler
	compiler, err := compiler.New(compiler.Options{
		UpstreamFactory: upstream.NewOpenAIModel,
	})
	if err != nil {
		return fmt.Errorf("new compiler: %w", err)
	}

	// Compile the program
	program, err := compiler.Compile(config)
	if err != nil {
		return fmt.Errorf("compile program: %w", err)
	}

	// Sort the public models
	publicModels := make([]string, 0, len(program.PublicModels))
	for name := range program.PublicModels {
		publicModels = append(publicModels, name)
	}
	sort.Strings(publicModels)

	slog.Info("loaded configuration",
		"path", cli.Config,
		"public_models", publicModels,
	)

	// Create the server
	srv, err := server.New(ctx, program.PublicModels, c.Address, c.MetricsAddress, c.MaxBodyBytes)
	if err != nil {
		return fmt.Errorf("new server: %w", err)
	}

	// Run the server
	if err := srv.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("run server: %w", err)
	}

	slog.Info("server stopped")
	return nil
}
