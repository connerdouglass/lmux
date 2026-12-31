package server

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/connerdouglass/lmux/metrics"
	"github.com/connerdouglass/lmux/routing"
)

// ReloadResult describes a successful configuration reload.
type ReloadResult struct {
	Generation   uint64   `json:"generation"`
	ConfigHash   string   `json:"config_hash"`
	PublicModels []string `json:"public_models"`
	ConfigPath   string   `json:"config_path"`
}

func (s *server) ConfigPath() string {
	if v := s.configPath.Load(); v != nil {
		return v.(string)
	}
	return ""
}

func (s *server) SetConfigPath(path string) {
	s.configPath.Store(path)
}

func (s *server) Reload(ctx context.Context, configPath string) (*ReloadResult, error) {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	if configPath == "" {
		configPath = s.ConfigPath()
	}
	if configPath == "" {
		return nil, fmt.Errorf("config path is not set")
	}

	if s.compiler == nil {
		return nil, fmt.Errorf("reload is not enabled for this server")
	}

	limitRegistry := s.compiler.LimitRegistry()
	committed := false
	if limitRegistry != nil {
		limitRegistry.BeginStaging()
		defer func() {
			if !committed {
				limitRegistry.DiscardStaging()
			}
		}()
	}

	program, configHash, err := loadProgram(configPath, s.compiler)
	if err != nil {
		metrics.ConfigReloadsTotal.WithLabelValues("failure").Inc()
		return nil, err
	}

	number := generationCounter.Add(1)
	gen, err := newGraphGeneration(ctx, number, configHash, program.PublicModels)
	if err != nil {
		metrics.ConfigReloadsTotal.WithLabelValues("failure").Inc()
		return nil, err
	}
	routing.RegisterLimitSources(program.PublicModels)

	old := s.current.Swap(gen)
	s.configPath.Store(configPath)
	if old != nil {
		routing.SetLimitSourcesActive(old.publicModels, false)
	}

	if limitRegistry != nil {
		activeLimits := routing.CollectLimitIdentities(program.PublicModels)
		limitRegistry.CommitStaging(activeLimits)
		committed = true
	}

	pruneReloadMetrics(program.PublicModels)
	setConfigGenerationGauge(number, configHash)

	result := &ReloadResult{
		Generation:   number,
		ConfigHash:   configHash,
		ConfigPath:   configPath,
		PublicModels: sortedPublicModelNames(program.PublicModels),
	}

	metrics.ConfigReloadsTotal.WithLabelValues("success").Inc()
	metrics.ConfigLastReloadSuccess.Set(float64(time.Now().Unix()))

	if old != nil {
		go s.drainGeneration(old)
	}

	slog.Info("configuration reloaded",
		"generation", number,
		"config_path", configPath,
		"public_models", len(result.PublicModels),
	)

	return result, nil
}

func (s *server) drainGeneration(old *graphGeneration) {
	old.retire()
	drainCtx, cancel := context.WithTimeout(context.Background(), routing.DrainTimeout)
	defer cancel()
	old.waitDrain(drainCtx)
	routing.UnregisterLimitSources(old.publicModels)
	if drainCtx.Err() != nil {
		slog.Warn("timed out waiting for in-flight requests to drain after reload",
			"generation", old.number,
			"timeout", routing.DrainTimeout,
		)
	}
}

func pruneReloadMetrics(models map[string]routing.Model) {
	active := routing.CollectActiveMetricLabels(models)
	prunePublicModelGauges(active.PublicModels)
	pruneModelGauges(active)
}
