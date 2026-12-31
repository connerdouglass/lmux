package main

import (
	"fmt"

	"github.com/connerdouglass/lmux/internal/buildinfo"
)

// VersionCmd prints build metadata.
type VersionCmd struct{}

func (c *VersionCmd) Run() error {
	fmt.Printf(
		"lmux %s (commit %s, %s)\n",
		buildinfo.Version,
		buildinfo.Commit,
		buildinfo.GoVersion(),
	)
	return nil
}
