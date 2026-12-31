<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/public/logo-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/public/logo-light.svg" />
  <img src="docs/public/logo-light.svg" width="260" alt="lmux" />
</picture>

**A programmable LLM gateway for local and cloud inference.**

[Website](https://lmux.sh) ·
[Getting started](https://lmux.sh/getting-started) ·
[Cookbook](https://lmux.sh/cookbook) ·
[Configuration](https://lmux.sh/configuration) ·
[Releases](https://github.com/connerdouglass/lmux/releases)

[![CI](https://github.com/connerdouglass/lmux/actions/workflows/ci.yml/badge.svg)](https://github.com/connerdouglass/lmux/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/connerdouglass/lmux)](https://github.com/connerdouglass/lmux/releases)
[![License](https://img.shields.io/github/license/connerdouglass/lmux)](LICENSE)

</div>

When your gaming PC, MacBook, or homelab node goes offline or is busy loading a model, client apps should not have to change endpoints or model names. lmux is an OpenAI-compatible HTTP proxy you configure with short routing expressions instead of imperative proxy rules—try local inference first, fall back to another machine or a cloud API, balance across GPUs, or skip nodes that are still cold. It is a programmable alternative to tools such as [LiteLLM](https://github.com/BerriAI/litellm), not a feature-for-feature replacement.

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

### Quick start

Save the config above as `lmux.conf`, validate and run with Docker, then send a request:

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" \
  ghcr.io/connerdouglass/lmux:latest validate

docker run --rm -p 9991:9991 -v "$PWD/lmux.conf:/lmux.conf:ro" \
  ghcr.io/connerdouglass/lmux:latest

curl -s http://127.0.0.1:9991/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"assistant","messages":[{"role":"user","content":"Hello"}]}'
```

For native binaries, Docker networking on Linux when Ollama listens on localhost only, and your first successful request, see **[Getting started](https://lmux.sh/getting-started)**. Homelab routing patterns (local/cloud fallback, multi-GPU, `loaded`, `classify`) are in the **[Inference routing cookbook](https://lmux.sh/cookbook)**.

## Documentation

- **[Getting started](https://lmux.sh/getting-started)** — Docker, binaries, first request
- **[Inference routing cookbook](https://lmux.sh/cookbook)** — practical homelab recipes (recommended)
- [Configuration reference](https://lmux.sh/configuration) — syntax, upstreams, models, maps
- [Builtin functions](https://lmux.sh/functions) — `priority`, `race`, `classify`, and others
- [API compatibility](https://lmux.sh/api-compatibility) · [Observability](https://lmux.sh/observability)
- [Examples index](https://lmux.sh/examples) — links into the cookbook and `docs/examples/*.conf` files

[`docker-compose.example.yaml`](docker-compose.example.yaml) shows a minimal compose file using the published image.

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