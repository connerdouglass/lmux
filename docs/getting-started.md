---
title: Getting started
description: Run lmux with Docker or a release binary, reach Ollama from containers on Linux, and send your first chat completion request.
---

# Getting started

You need [Docker](https://docs.docker.com/get-docker/) and an OpenAI-compatible upstream on the host (for example [Ollama](https://ollama.com/) on port `11434`). Cloud fallback is optional; see [Local-only (no cloud)](#local-only-no-cloud) below.

## Docker

### 1. Create `lmux.conf`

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

### 2. Validate the published image

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" \
  ghcr.io/connerdouglass/lmux:latest validate
```

### 3. Run lmux

**Docker Desktop (macOS/Windows)** — host port publishing is enough; Ollama on the host is reachable at `host.docker.internal`:

```sh
docker run --rm -p 9991:9991 -p 9992:9992 \
  -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  --add-host=host.docker.internal:host-gateway \
  ghcr.io/connerdouglass/lmux:latest
```

### Linux networking with Ollama on the host

A normal Ollama install listens on `127.0.0.1:11434` only ([Ollama FAQ](https://docs.ollama.com/faq)). Traffic from a bridge-networked container to `host.docker.internal` or the docker bridge IP never hits that socket, so the quickstart commands above will not reach Ollama until you change how Ollama or lmux is networked.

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

### Local-only (no cloud) {#local-only-no-cloud}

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

[`docker-compose.example.yaml`](https://github.com/connerdouglass/lmux/blob/master/docker-compose.example.yaml) shows a minimal compose file using the same published image.

## Binaries

### Prebuilt releases

Release assets are attached to [GitHub Releases](https://github.com/connerdouglass/lmux/releases). Pick the archive for your OS and CPU:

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

### Build from source

With [Go](https://go.dev/dl/) 1.26+:

```sh
git clone https://github.com/connerdouglass/lmux.git
cd lmux
go build -o lmux ./cmd
export OPENAI_API_KEY=sk-...   # if your config references it
./lmux validate
./lmux serve
```

Use `localhost` in `baseurl` instead of `host.docker.internal` when lmux runs on the same machine as Ollama.

## First request

With lmux listening on port `9991`:

```sh
curl -s http://localhost:9991/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "assistant",
    "messages": [{"role": "user", "content": "Say hello in one sentence."}]
  }'
```

List public models with `curl -s http://localhost:9991/v1/models`.

Next steps: the [Inference routing cookbook](cookbook.md) walks through local/cloud fallback, multi-GPU load balancing, and other homelab patterns.