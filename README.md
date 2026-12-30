# lmux

**A programmable LLM gateway for local and cloud inference.**

Define how your models are selected, load-balanced, and recovered from failures using a composable, declarative routing language.

Hybrid setups usually need more than a static upstream URL: try the gaming PC first, fall back to a laptop or cloud API when it is down, spread work across GPUs, or skip a node that is still loading a model. lmux is an OpenAI-compatible HTTP proxy you configure with routing expressions instead of a pile of imperative rules. If you have outgrown fixed proxy tables but do not need a full provider framework, it is a programmable alternative to tools such as [LiteLLM](https://github.com/BerriAI/litellm)—not a feature-for-feature replacement.

```conf
upstream ollama {
    baseurl = "http://host.docker.internal:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model assistant = priority(
    healthy(ollama["qwen2.5:7b"], 10s),
    openai["gpt-4o-mini"],
)
```

Clients call lmux like any OpenAI API: one stable model name (`assistant` above), while lmux picks the upstream, rewrites the model field, and tries the next candidate when one fails.

## Quick start (Docker)

You need [Docker](https://docs.docker.com/get-docker/) and an OpenAI-compatible upstream on the host (for example [Ollama](https://ollama.com/) on port `11434`). Cloud fallback is optional; omit the `openai` upstream and the second argument to `priority` if you only run locally.

**1. Create `lmux.conf` in your working directory:**

```conf
upstream ollama {
    baseurl = "http://host.docker.internal:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model assistant = priority(
    ollama["qwen2.5:7b"],
    openai["gpt-4o-mini"],
)
```

Use a model name you have pulled in Ollama (`ollama pull qwen2.5:7b`). For local-only routing, replace the `public model` line with:

```conf
public model assistant = ollama["qwen2.5:7b"]
```

**2. Validate and run the published image:**

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" \
  ghcr.io/connerdouglass/lmux:latest validate

docker run --rm -p 9991:9991 -p 9992:9992 \
  -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  --add-host=host.docker.internal:host-gateway \
  ghcr.io/connerdouglass/lmux:latest
```

- **Docker Desktop** (macOS/Windows): `host.docker.internal` reaches the host; `--add-host=host.docker.internal:host-gateway` is still fine on recent versions.
- **Linux**: containers do not get `host.docker.internal` by default. Keep `--add-host=host.docker.internal:host-gateway`, or set `baseurl` to your host gateway IP and Ollama's port (often `http://172.17.0.1:11434/v1`).

The container listens on `0.0.0.0:9991` for API traffic and `0.0.0.0:9992` for Prometheus metrics. Logs go to stderr as JSON by default.

**3. Send a request:**

```sh
curl -s http://localhost:9991/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "assistant",
    "messages": [{"role": "user", "content": "Say hello in one sentence."}]
  }'
```

List public models with `curl -s http://localhost:9991/v1/models`.

### Without Docker

[Install Go](https://go.dev/dl/) 1.26+, clone this repository, and build:

```sh
go build -o lmux ./cmd
export OPENAI_API_KEY=sk-...   # if your config references it
./lmux validate
./lmux serve
```

Use `localhost` in `baseurl` instead of `host.docker.internal` when lmux runs on the same machine as Ollama.

## API compatibility

lmux implements a subset of the OpenAI HTTP API:

| Endpoint | Notes |
| --- | --- |
| `GET /v1/models` | Lists `public` models from your config. |
| `GET /v1/models/{model}` | Metadata for one public model. |
| `POST /v1/chat/completions` | Non-streaming and streaming (`text/event-stream`) responses are proxied from the chosen upstream. |
| `GET /models`, `GET /models/{model}`, `POST /chat/completions` | Same handlers without the `/v1` prefix. |

**Not supported today:** other OpenAI routes (for example `/v1/embeddings`, `/v1/responses`, `/v1/audio/*`), provider-specific features outside what your upstream exposes, and built-in API keys for lmux itself (upstream keys live in config via `apikey` / `env.*`).

**Request handling:** lmux reads the JSON `model` field, selects the matching public model expression, rewrites `model` to the upstream model name, strips hop-by-hop headers, and replaces the caller's `Authorization` and `Cookie` with the upstream API key when configured. Unknown public models return `404`. If every routing candidate fails, the response is an OpenAI-style error (for example `503` when no backend is available, or `429` when backends were rate limited).

## Observability

Prometheus metrics are served on port `9992` at `/metrics`. The default metric `lmux_model_healthy` reports health-check state per model label when you use `healthy(...)`.

Logging uses the standard library `slog` on stderr. Set `--log-level` (`debug`, `info`, `warn`, `error`) or `LMUX_LOG_LEVEL`. Set `--log-format text` or `LMUX_LOG_FORMAT=text` for human-readable logs.

## Documentation

- [Configuration reference](docs/configuration.md) — syntax, upstreams, models, maps
- [Builtin functions](docs/functions.md) — `priority`, `race`, `classify`, `request.endpoint`, and others
- [Examples](docs/examples.md) — multi-GPU, `loaded`, `classify`, and override recipes

[`docker-compose.example.yaml`](docker-compose.example.yaml) shows a minimal compose file using the same published image.

## Building the image locally

```sh
docker build -t lmux .
docker run --rm -p 9991:9991 -v "$PWD/lmux.conf:/lmux.conf:ro" lmux
```

The image runs `serve` by default and reads `/lmux.conf`. Pass another command (for example `validate`) after the image name when needed:

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" lmux validate
```

## License

lmux is licensed under the [Apache License, Version 2.0](LICENSE).
