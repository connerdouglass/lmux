// Package buildinfo holds release metadata injected at link time.
package buildinfo

import "runtime"

// Version is the lmux release version (e.g. 0.3.0).
var Version = "dev"

// Commit is the VCS revision lmux was built from.
var Commit = "unknown"

// GoVersion returns the Go toolchain version used to build lmux.
func GoVersion() string {
	return runtime.Version()
}
