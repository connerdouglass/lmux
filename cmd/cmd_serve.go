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

	compiler, err := compiler.New(compiler.Options{
		UpstreamFactory: upstream.NewOpenAIModel,
	})
	if err != nil {
		return fmt.Errorf("new compiler: %w", err)
	}

	program, err := compiler.Compile(config)
	if err != nil {
		return fmt.Errorf("compile program: %w", err)
	}

	publicModels := make([]string, 0, len(program.PublicModels))
	for name := range program.PublicModels {
		publicModels = append(publicModels, name)
	}
	sort.Strings(publicModels)

	slog.Info("loaded configuration",
		"path", cli.Config,
		"public_models", publicModels,
	)

	srv := server.New(program.PublicModels)
	if err := srv.Run(ctx, "0.0.0.0:9991"); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("run server: %w", err)
	}

	slog.Info("server stopped")
	return nil
}
