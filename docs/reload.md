---
title: Hot reload
description: Reload lmux configuration without restarting the process.
---

# Hot reload

lmux can swap routing configuration at runtime. Requests that already started keep using the graph generation they began with; new requests use the newly loaded configuration after a successful reload.

## `lmux reload`

The running server listens on a Unix domain socket (default `/tmp/lmux.sock`, or `$XDG_RUNTIME_DIR/lmux.sock` when set). The CLI talks to that socket over HTTP.

```sh
# Reload from the path the server started with (or last successful --config)
lmux reload

# Reload from a specific file (also becomes the path used for SIGHUP reloads)
lmux reload --config ./lmux.conf

# Custom socket (must match serve --control-socket / LMUX_CONTROL_SOCKET)
lmux reload --socket /tmp/lmux.sock
```

Relative `--config` paths are resolved against your current working directory and sent to the server as an absolute path.

### Docker

The container image uses an exec-form entrypoint so `lmux` is PID 1 and receives signals correctly.

```sh
docker exec my-lmux lmux reload
docker exec my-lmux lmux reload --config /lmux.conf
docker kill -s HUP my-lmux
```

Mount the configuration file into the container at a stable path. The binary is on `PATH` at `/usr/local/bin/lmux` (and also available as `/lmux` for the entrypoint). The default control socket is `/tmp/lmux.sock` inside the container when `XDG_RUNTIME_DIR` is unset, which is writable for the non-root image user.

## SIGHUP

Sending `SIGHUP` reloads from the current configuration path (the path from `lmux serve --config` or the last successful `lmux reload --config`). Errors are logged and the previous configuration stays active.

## What reloads

- Public models and routing graphs (`priority`, `healthy`, `limit`, and the rest of the DSL)
- Upstream base URLs, API keys from environment, and model strings

## What requires a restart

These are process-level settings and cannot change without restarting `lmux serve`:

- OpenAI API listen address (`--addr` / `LMUX_ADDRESS`)
- Metrics listen address (`--metrics-addr` / `LMUX_METRICS_ADDRESS`)
- Control socket path (`--control-socket` / `LMUX_CONTROL_SOCKET`)

## Failure behavior

Reload parses, compiles, and runs startup probes (including the first `healthy()` check) on the candidate graph before swapping. If any step fails, the active graph is unchanged and `lmux reload` exits with a non-zero status and prints the same style of errors as startup.

## Limits and health across reloads

Each configuration generation builds fresh `limit()` and `healthy()` wrappers. A successful reload does **not** copy in-flight counts or health status from the previous generation.

For `limit()`, counters start at zero on the new generation. In-flight requests on the old generation still hold their original slots until they finish. Until those requests drain, **effective** concurrency toward the same upstream can briefly exceed the configured cap (old slots plus new-generation acquisitions).

For `healthy()`, each new wrapper starts unknown until its initial ping during startup of the candidate graph (before the swap). Probe goroutines from the retired generation stop after the swap.

Gauge metrics (`lmux_model_healthy`, `lmux_model_loaded`, `lmux_inflight_requests`, `lmux_config_generation`) drop label sets that no longer exist after a successful reload. `lmux_limit_inflight` and `lmux_limit_capacity` are computed at scrape time from live `limit()` wrappers (including draining generations for in-flight), labeled by public `model`, `upstream`, and `upstream_model`, so values do not go stale or negative. Counter metrics (`lmux_limit_rejections_total`, `lmux_upstream_requests_total`, `lmux_failovers_total`, and related counters) keep historical series for removed upstreams until process restart.

## In-flight requests

Each request captures the active generation at the start of handling and keeps that routing graph until the response body is fully written (including streaming). After a successful swap, the previous generation stops background probes, waits for in-flight work to drain (with a bounded timeout), then tears down.

## Metrics

See [Observability](./observability.md) for `lmux_config_reloads_total`, `lmux_config_generation`, and `lmux_config_last_reload_success_timestamp_seconds`.