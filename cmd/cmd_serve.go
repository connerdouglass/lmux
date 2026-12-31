package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"syscall"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/dsl"
	"github.com/connerdouglass/lmux/routing"
	"github.com/connerdouglass/lmux/server"
	"github.com/connerdouglass/lmux/upstream"
)

type ServeCmd struct {
	Config         string `name:"config" help:"The configuration file to use" default:"lmux.conf" env:"LMUX_CONFIG"`
	Address        string `name:"addr" help:"The address to bind to" default:":9991" env:"LMUX_ADDRESS"`
	MetricsAddress string `name:"metrics-addr" help:"The address to bind the metrics server to" default:":9992" env:"LMUX_METRICS_ADDRESS"`
	ControlSocket  string `name:"control-socket" help:"Unix socket for lmux reload (empty uses $XDG_RUNTIME_DIR/lmux.sock or /tmp/lmux.sock)" env:"LMUX_CONTROL_SOCKET"`
}

func (c *ServeCmd) Run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	limitRegistry := routing.NewLimitRegistry()
	healthRegistry := routing.NewHealthRegistry()

	comp, err := compiler.New(compiler.Options{
		UpstreamFactory: upstream.NewOpenAIModel,
		LimitRegistry:   limitRegistry,
		HealthRegistry:  healthRegistry,
	})
	if err != nil {
		return fmt.Errorf("new compiler: %w", err)
	}

	program, configHash, err := loadServeProgram(c.Config, comp)
	if err != nil {
		return err
	}
	if limitRegistry != nil {
		limitRegistry.SetActiveLimits(routing.CollectLimitIdentities(program.PublicModels))
	}

	publicModels := sortedModelNames(program.PublicModels)
	slog.Info("loaded configuration",
		"path", c.Config,
		"public_models", publicModels,
	)

	srv, err := server.NewWithOptions(ctx, server.Options{
		PublicModels:  program.PublicModels,
		Addr:          c.Address,
		MetricsAddr:   c.MetricsAddress,
		ControlSocket: c.ControlSocket,
		ConfigPath:    c.Config,
		Compiler:      comp,
		ConfigHash:    configHash,
	})
	if err != nil {
		return fmt.Errorf("new server: %w", err)
	}

	sigHUP := make(chan os.Signal, 1)
	signal.Notify(sigHUP, syscall.SIGHUP)
	defer signal.Stop(sigHUP)

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-sigHUP:
				if _, err := srv.Reload(ctx, ""); err != nil {
					slog.Error("config reload failed", "error", err)
					continue
				}
				slog.Info("config reloaded from SIGHUP", "path", srv.ConfigPath())
			}
		}
	}()

	if err := srv.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("run server: %w", err)
	}

	slog.Info("server stopped")
	return nil
}

func loadServeProgram(configPath string, comp *compiler.Compiler) (*compiler.Program, string, error) {
	config, err := dsl.ParseConfigFile(configPath)
	if err != nil {
		return nil, "", fmt.Errorf("parse config file: %w", err)
	}

	program, err := comp.Compile(config)
	if err != nil {
		return nil, "", fmt.Errorf("compile program: %w", err)
	}

	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, "", fmt.Errorf("read config file: %w", err)
	}
	digest := sha256.Sum256(raw)
	sum := hex.EncodeToString(digest[:8])
	return program, sum, nil
}

func sortedModelNames(models map[string]routing.Model) []string {
	names := make([]string, 0, len(models))
	for name := range models {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
