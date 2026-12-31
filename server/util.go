package server

import (
	"sort"

	"github.com/connerdouglass/lmux/routing"
)

func sortedPublicModelNames(models map[string]routing.Model) []string {
	names := make([]string, 0, len(models))
	for name := range models {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
