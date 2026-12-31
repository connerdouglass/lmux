#!/bin/sh
set -eu

version="${VERSION:-dev}"
version="${version#v}"
commit="${COMMIT:-unknown}"

printf '%s' "-s -w -X github.com/connerdouglass/lmux/internal/buildinfo.Version=${version} -X github.com/connerdouglass/lmux/internal/buildinfo.Commit=${commit}"