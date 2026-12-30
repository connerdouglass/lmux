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

You need [Docker](https://docs.docker.com/get-docker/) and an OpenAI-compatible upstream on the host (for example [Ollama](https://ollama.com/) on port `11434`). Cloud fallback is optional; see [local-only](#local-only-no-cloud) below.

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

Use a model name you have pulled in Ollama (`ollama pull qwen2.5:7b`). Upstream model references must use a quoted name (for example `ollama["qwen2.5:7b"]`, not `ollama[qwen2.5:7b]`).

**2. Validate the published image:**

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" \
  ghcr.io/connerdouglass/lmux:latest validate
```

**3. Run lmux**

**Docker Desktop (macOS/Windows)** — host port publishing is enough; Ollama on the host is reachable at `host.docker.internal`:

```sh
docker run --rm -p 9991:9991 -p 9992:9992 \
  -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  --add-host=host.docker.internal:host-gateway \
  ghcr.io/connerdouglass/lmux:latest
```

**Linux with Ollama on the host** — a normal Ollama install listens on `127.0.0.1:11434` only ([Ollama FAQ](https://docs.ollama.com/faq)). Traffic from a bridge-networked container to `host.docker.internal` or the docker bridge IP never hits that socket, so the quickstart commands above will not reach Ollama until you change how Ollama or lmux is networked.

Pick one:

| Approach | `lmux.conf` `baseurl` | `docker run` |
| --- | --- | --- |
| **Host network (keeps Ollama on localhost)** | `http://127.0.0.1:11434/v1` | Add `--network host` (do not publish `-p 9991:9991`; lmux binds the host’s `9991`/`9992` directly) |
| **Expose Ollama on all interfaces** | `http://host.docker.internal:11434/v1` (unchanged) | Same as Docker Desktop (`-p` and `--add-host=host.docker.internal:host-gateway`) after configuring Ollama |

For **host network**, change the `baseurl` line, then:

```sh
docker run --rm --network host \
  -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  ghcr.io/connerdouglass/lmux:latest
```

For **exposed Ollama**, set `OLLAMA_HOST=0.0.0.0:11434` on the Ollama service and restart it ([Linux systemd steps](https://docs.ollama.com/faq#setting-environment-variables-on-linux)). Ollama then accepts connections from Docker and from other machines on your LAN—use only on networks you trust.

### Local-only (no cloud)

Use a config with no `openai` upstream and no `OPENAI_API_KEY`:

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
    apikey = ""
}

public model assistant = ollama["qwen2.5:7b"]
```

On Linux with default Ollama binding, run with `--network host` as above. On Docker Desktop, use `host.docker.internal` in `baseurl` and the published-port `docker run` from step 3.

Logs go to stderr as JSON by default. With bridge networking, the API is on `localhost:9991`; with `--network host`, the same ports on the host.

**4. Send a request:**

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

**Prebuilt binary (since v0.1.15).** Release assets are attached to [GitHub Releases](https://github.com/connerdouglass/lmux/releases). Pick the archive for your OS and CPU:

| Platform | File |
| --- | --- |
| Linux x86_64 | `lmux_<version>_linux-amd64.tar.gz` |
| Linux arm64 | `lmux_<version>_linux-arm64.tar.gz` |
| macOS x86_64 | `lmux_<version>_darwin-amd64.tar.gz` |
| macOS Apple Silicon | `lmux_<version>_darwin-arm64.tar.gz` |
| Windows x86_64 | `lmux_<version>_windows-amd64.zip` |
| Windows arm64 | `lmux_<version>_windows-arm64.zip` |

Each release also ships `SHA256SUMS` for those archives. Example on Linux amd64:

```sh
version=0.1.15
curl -LO "https://github.com/connerdouglass/lmux/releases/download/v${version}/lmux_${version}_linux-amd64.tar.gz"
curl -LO "https://github.com/connerdouglass/lmux/releases/download/v${version}/SHA256SUMS"
sha256sum -c SHA256SUMS --ignore-missing
tar xzf "lmux_${version}_linux-amd64.tar.gz"
export OPENAI_API_KEY=sk-...   # if your config references it
./lmux validate
./lmux serve
```

Container images for the same tags are on `ghcr.io/connerdouglass/lmux` (`v0.1.15`, `latest`, and semver aliases) for `linux/amd64` and `linux/arm64`.

**Build from source** with [Go](https://go.dev/dl/) 1.26+:

```sh
go build -o lmux ./cmd
export OPENAI_API_KEY=sk-...   # if your config references it
./lmux validate
./lmux serve
```

Use `localhost` in `baseurl` instead of `host.docker.internal` when lmux runs on the same machine as Ollama.

### Routing recipes

Hybrid homelab setups are the main focus of the docs. Start with the **[Inference routing cookbook](docs/cookbook.md)** for local/cloud fallback, multi-GPU load balancing, `loaded`, overrides, `classify`, and keeping sensitive traffic local—with failure modes and streaming behaviour spelled out.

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

- **[Inference routing cookbook](docs/cookbook.md)** — practical recipes for local + cloud homelabs (recommended starting point)
- [Configuration reference](docs/configuration.md) — syntax, upstreams, models, maps
- [Builtin functions](docs/functions.md) — `priority`, `race`, `classify`, `request.endpoint`, and others
- [Examples index](docs/examples.md) — links into the cookbook and `docs/examples/*.conf` files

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
