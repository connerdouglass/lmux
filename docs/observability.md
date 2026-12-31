---
title: Observability
description: Prometheus metrics and structured logging exposed by lmux.
---

# Observability

## Metrics

Prometheus metrics are served on port `9992` at `/metrics`. The default metric `lmux_model_healthy` reports health-check state per model label when you use `healthy(...)`.

## Logging

Logging uses the standard library `slog` on stderr. Set `--log-level` (`debug`, `info`, `warn`, `error`) or `LMUX_LOG_LEVEL`. Set `--log-format text` or `LMUX_LOG_FORMAT=text` for human-readable logs.