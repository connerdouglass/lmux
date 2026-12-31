---
title: Observability
description: Prometheus metrics, Grafana dashboard, and structured logging exposed by lmux.
---

# Observability

## Metrics endpoint

Prometheus metrics are served on port `9992` at `/metrics`. lmux also exposes the standard Go runtime and process collectors alongside the application metrics below.

## Metric reference

| Metric | Type | Labels | Meaning |
| --- | --- | --- | --- |
| `lmux_build_info` | Gauge | `version`, `commit`, `go_version` | Always `1`; carries build metadata (injected at link time; `commit` is the short Git SHA). |
| `lmux_requests_total` | Counter | `model`, `status` | Chat completion requests (`status` is `2xx`, `4xx`, `5xx`, or `other`). Rejected chat bodies (HTTP 400) and unknown public models (HTTP 404) always use the `_unknown` model label; client-supplied model names from those requests are never used as label values. |
| `lmux_request_duration_seconds` | Histogram | `model` | End-to-end request time until the response body is fully written (includes streaming). Recorded only for routed chat completions. |
| `lmux_time_to_first_token_seconds` | Histogram | `model`, `upstream` | Streaming only: time from when lmux receives the client request until the first non-empty model token (content, reasoning, or tool call delta) is forwarded to the client. Includes failover and queue time; `upstream` is the configured upstream that served the stream. Not recorded for non-streaming responses. |
| `lmux_upstream_time_to_first_token_seconds` | Histogram | `upstream`, `upstream_model` | Streaming only: time from when lmux sends the request to that upstream until its first non-empty streamed token arrives. Measures only that server’s latency (no failover time). |
| `lmux_inflight_requests` | Gauge | `model` | In-flight routed chat completion requests per public model. |
| `lmux_upstream_requests_total` | Counter | `model`, `upstream`, `upstream_model`, `outcome` | Each routing candidate attempt (`outcome`: `success`, `error`, `timeout`, `rate_limited`, `unavailable`). |
| `lmux_failovers_total` | Counter | `model`, `from_upstream`, `reason` | Times lmux advanced to another candidate after a failed try (`reason` uses the same bounded values as upstream outcomes, plus `limit` for `limit()` rejections). Not incremented when the last candidate fails. `from_upstream` is the configured upstream that failed; when a multi-candidate combinator exhausts candidates without a specific upstream invoke (for example `loaded()` with no loaded model), it is `_none`. Routing builtin names never appear as upstream labels. |
| `lmux_limit_inflight` | Gauge | `model`, `upstream`, `upstream_model` | In-flight slots inside `limit()` wrappers, summed at scrape time across active and draining generations. |
| `lmux_limit_capacity` | Gauge | `model`, `upstream`, `upstream_model` | Configured `limit()` capacity on the active generation (summed when one public model has multiple limits on the same upstream). |
| `lmux_limit_rejections_total` | Counter | `model`, `upstream`, `upstream_model` | Requests rejected because `limit()` had no free slots. |
| `lmux_model_healthy` | Gauge | `upstream`, `label` | `1` when `healthy()` marks the candidate up, otherwise `0`. `upstream` is the configured upstream name; `label` is the candidate’s `Label()` (the `label()` combinator name when `label()` wraps the candidate inside `healthy()`, otherwise the wrapped upstream model name). |
| `lmux_model_loaded` | Gauge | `upstream`, `label` | Same label semantics as `lmux_model_healthy`; updated only from `loaded()` probes. |
| `lmux_config_reloads_total` | Counter | `result` | Configuration reload attempts (`success` or `failure`). |
| `lmux_config_last_reload_success_timestamp_seconds` | Gauge | — | Unix time of the last successful reload. |
| `lmux_config_generation` | Gauge | `config_hash` | Active configuration generation number (short hash label). |

After a successful configuration reload, gauge series for removed upstreams or models are pruned automatically. Counter series for upstreams that no longer exist are left at their last value until `lmux` restarts.

Label cardinality is bounded to values from configuration: public model names, upstream names from `upstream { ... }` blocks, upstream model strings, and the fixed `_unknown` and `_none` sentinel labels (`_unknown` for unrecognized public models on rejected chat requests, `_none` for combinator exhaustion without an upstream invoke). The `label()` routing helper does not change Prometheus upstream labels; failover and upstream metrics use configured upstream names.

### Example PromQL

```promql
# Requests in the selected dashboard range (low volume — prefer increase)
sum by (model) (increase(lmux_requests_total[$__range]))

# Failovers in the selected time range
sum(increase(lmux_failovers_total[1h]))

# Client time to first token (streaming)
histogram_quantile(0.95, sum by (le, model) (rate(lmux_time_to_first_token_seconds_bucket[5m])))

# Per-upstream server time to first token
histogram_quantile(0.95, sum by (le, upstream) (rate(lmux_upstream_time_to_first_token_seconds_bucket[5m])))

# Health per configured upstream (filter with upstream label)
lmux_model_healthy{upstream="ollama-gamingpc-nvidia"}

# Which upstream is serving traffic (stack in Grafana)
sum by (upstream) (rate(lmux_upstream_requests_total{outcome="success"}[5m]))

# p95 end-to-end latency
histogram_quantile(0.95, sum by (le, model) (rate(lmux_request_duration_seconds_bucket[5m])))

# Build version on the running instance
lmux_build_info
```

## Grafana dashboard

A starter dashboard lives at [`deploy/grafana/lmux.json`](https://github.com/connerdouglass/lmux/blob/master/deploy/grafana/lmux.json). It uses a Prometheus datasource variable (no hardcoded UID), plus `model` and `upstream` template variables.

**Import:** Grafana → Dashboards → New → Import → Upload `deploy/grafana/lmux.json`, pick your Prometheus datasource.

**Provision:** mount the JSON and the files under `deploy/grafana/provisioning/` (see the observability compose example below). Grafana loads the dashboard from `/var/lib/grafana/dashboards/lmux.json`.

Counter panels use `increase(...[$__rate_interval])` bar charts (with a 1m query interval aligned to scrape) and `$__range` stat or bar-gauge totals so low-volume homelab traffic stays visible. Failover panels sit at the top; time-to-first-token panels cover client-visible latency and per-upstream server latency.

![lmux Grafana dashboard with traffic and failover panels after a demo workload](/grafana-dashboard.png)

## Local stack (lmux + Prometheus + Grafana)

```bash
cd deploy
docker compose -f docker-compose.observability.yml up --build -d
```

- lmux API: `http://localhost:9991`
- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (anonymous viewer enabled; admin password `admin`)

Send a chat completion, then open the **lmux** dashboard folder in Grafana.

## Build metadata

Release builds inject version and commit via `-ldflags` (see `scripts/build-ldflags.sh`; commit is shortened to 7 characters). Check a binary with:

```bash
lmux version
# lmux 0.4.0 (commit abcdef1, go1.26.1)

lmux --version
```

The same labels appear on `lmux_build_info`.

## Logging

Logging uses the standard library `slog` on stderr. Set `--log-level` (`debug`, `info`, `warn`, `error`) or `LMUX_LOG_LEVEL`. Set `--log-format text` or `LMUX_LOG_FORMAT=text` for human-readable logs.