package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	"github.com/connerdouglass/lmux/compiler"
	"github.com/connerdouglass/lmux/dsl"
)

func loadProgram(configPath string, comp *compiler.Compiler) (*compiler.Program, string, error) {
	config, err := dsl.ParseConfigFile(configPath)
	if err != nil {
		return nil, "", fmt.Errorf("parse config file: %w", err)
	}

	program, err := comp.Compile(config)
	if err != nil {
		return nil, "", fmt.Errorf("compile program: %w", err)
	}

	hash, err := hashConfigFile(configPath)
	if err != nil {
		return nil, "", err
	}

	return program, hash, nil
}

func hashConfigFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read config file: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8]), nil
}
