<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/public/logo-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/public/logo-light.svg" />
  <img src="docs/public/logo-light.svg" width="260" alt="lmux" />
</picture>

**Your AI infrastructure. One endpoint.**

[Website](https://lmux.sh) ·
[Getting started](https://lmux.sh/getting-started) ·
[Cookbook](https://lmux.sh/cookbook) ·
[Configuration](https://lmux.sh/configuration) ·
[Releases](https://github.com/connerdouglass/lmux/releases)

[![CI](https://github.com/connerdouglass/lmux/actions/workflows/ci.yml/badge.svg)](https://github.com/connerdouglass/lmux/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/connerdouglass/lmux)](https://github.com/connerdouglass/lmux/releases)
[![License](https://img.shields.io/github/license/connerdouglass/lmux)](LICENSE)

</div>

Route inference across your GPUs, local machines and cloud providers with a programmable configuration language. lmux is a programmable LLM gateway: one OpenAI-compatible endpoint for agents, chat UIs, and IDEs—local-first with cloud fallback when you need it, without rewriting client code. It is a programmable alternative to tools such as [LiteLLM](https://github.com/BerriAI/litellm), not a feature-for-feature replacement.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/public/architecture-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/public/architecture-light.svg" />
  <img src="docs/public/architecture-light.svg" width="900" alt="lmux routes client traffic to local GPUs and cloud inference APIs." />
</picture>

*Applications are decoupled from the physical machines and providers running inference.*

### Who it's for

| Audience | How lmux helps |
| --- | --- |
| Homelab enthusiasts with multiple GPU machines | Spread load with [`random()` / `healthy()`](https://lmux.sh/cookbook#recipe-2-—-load-balance-multiple-gpus) across gaming PCs and home servers. |
| Developers running autonomous AI agents around the clock | [`priority()` / `healthy()`](https://lmux.sh/cookbook#recipe-1-—-prefer-local-inference-with-cloud-fallback) fail over when a host reboots or Ollama is down. |
| Small businesses reducing cloud inference costs | Prefer local GPUs; cloud spend only when homelab capacity cannot serve—see [local + cloud fallback](https://lmux.sh/cookbook#recipe-1-—-prefer-local-inference-with-cloud-fallback). |
| Privacy-conscious users who want explicit control over where requests go | Keep sensitive traffic on LAN with [`classify()` and local-only routes](https://lmux.sh/cookbook#recipe-6-—-keep-potentially-sensitive-data-local). |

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

Save the config above as `lmux.conf`, validate and run with Docker (Docker Desktop on macOS/Windows is assumed), then send a request. On Linux with Ollama bound to localhost only, see **[Getting started](https://lmux.sh/getting-started)** for networking.

```sh
export OPENAI_API_KEY=sk-...   # optional cloud fallback in the config above

docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  ghcr.io/connerdouglass/lmux:latest validate

docker run --rm -p 9991:9991 -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  --add-host=host.docker.internal:host-gateway \
  ghcr.io/connerdouglass/lmux:latest

curl -s http://127.0.0.1:9991/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"assistant","messages":[{"role":"user","content":"Hello"}]}'
```

For native binaries and homelab routing patterns (local/cloud fallback, multi-GPU, `loaded`, `classify`), see **[Getting started](https://lmux.sh/getting-started)** and the **[Inference routing cookbook](https://lmux.sh/cookbook)**.

## Documentation

- **[Getting started](https://lmux.sh/getting-started)** — Docker, binaries, first request
- **[Inference routing cookbook](https://lmux.sh/cookbook)** — practical homelab recipes (recommended)
- [Configuration reference](https://lmux.sh/configuration) — syntax, upstreams, models, maps
- [Hot reload](https://lmux.sh/reload) — `lmux reload`, SIGHUP, and Docker `exec`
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