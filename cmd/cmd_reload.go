package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/connerdouglass/lmux/server"
)

type ReloadCmd struct {
	Config string `name:"config" help:"Optional configuration file for this reload and future SIGHUP reloads" env:"LMUX_CONFIG"`
	Socket string `name:"socket" help:"Unix control socket path" env:"LMUX_CONTROL_SOCKET"`
}

func (c *ReloadCmd) Run() error {
	socket := strings.TrimSpace(c.Socket)
	if socket == "" {
		socket = server.DefaultControlSocket()
	}

	configPath, err := resolveReloadConfigPath(strings.TrimSpace(c.Config))
	if err != nil {
		return err
	}

	body := map[string]string{}
	if configPath != "" {
		body["config"] = configPath
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal reload request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, "http://unix"+server.ControlReloadPath, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create reload request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := http.Client{
		Transport: &http.Transport{
			DialContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return net.Dial("unix", socket)
			},
		},
	}

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reload request failed: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("read reload response: %w", err)
	}

	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Generation   uint64   `json:"generation"`
			PublicModels []string `json:"public_models"`
			ConfigPath   string   `json:"config_path"`
		} `json:"result"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return fmt.Errorf("decode reload response: %w", err)
	}

	if res.StatusCode >= 400 || !response.OK {
		if response.Error != "" {
			return fmt.Errorf("%s", response.Error)
		}
		return fmt.Errorf("reload failed with status %s", res.Status)
	}

	fmt.Printf(
		"Reloaded configuration (generation %d, %d public models)\n",
		response.Result.Generation,
		len(response.Result.PublicModels),
	)
	for _, name := range response.Result.PublicModels {
		fmt.Printf("  - %s\n", name)
	}
	return nil
}

func resolveReloadConfigPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}

	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve config path: %w", err)
		}
		path = filepath.Join(cwd, path)
	}
	return filepath.Clean(path), nil
}
