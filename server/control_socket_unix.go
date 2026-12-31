//go:build unix

package server

import (
	"fmt"
	"os"
	"syscall"
)

func socketIdentityForPath(path string) (socketIdentity, error) {
	var id socketIdentity
	info, err := os.Stat(path)
	if err != nil {
		return id, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return id, fmt.Errorf("unsupported stat for %q", path)
	}
	id.dev = uint64(stat.Dev)
	id.ino = stat.Ino
	return id, nil
}

func removeControlSocketIfOwned(path string, owned socketIdentity) {
	current, err := socketIdentityForPath(path)
	if err != nil {
		return
	}
	if current.dev == owned.dev && current.ino == owned.ino {
		_ = os.Remove(path)
	}
}
