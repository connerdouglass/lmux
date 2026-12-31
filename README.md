# lmux

**A programmable LLM gateway for local and cloud inference.**

Define how your models are selected, load-balanced, and recovered from failures using a composable, declarative routing language.

Hybrid setups usually need more than a static upstream URL: try the gaming PC first, fall back to a laptop or cloud API when it is down, spread work across GPUs, or skip a node that is still loading a model. lmux is an OpenAI-compatible HTTP proxy you configure with routing expressions instead of a pile of imperative rules. If you have outgrown fixed proxy tables but do not need a full provider framework, it is a programmable alternative to tools such as [LiteLLM](https://github.com/BerriAI/litellm)—not a feature-for-feature replacement.

**Documentation:** [lmux.sh](https://lmux.sh) · **[Getting started](docs/getting-started.md)** · **[Routing cookbook](docs/cookbook.md)**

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

## Quick start

Use Docker with a config file, validate, run, and send a request—see **[Getting started](docs/getting-started.md)** (including **Linux networking** when Ollama listens on localhost only).

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" \
  ghcr.io/connerdouglass/lmux:latest validate
```

Hybrid homelab patterns (local/cloud fallback, multi-GPU, `loaded`, `classify`) are in the **[Inference routing cookbook](docs/cookbook.md)**.

## Documentation

- **[Getting started](docs/getting-started.md)** — Docker, binaries, first request
- **[Inference routing cookbook](docs/cookbook.md)** — practical homelab recipes (recommended)
- [Configuration reference](docs/configuration.md) — syntax, upstreams, models, maps
- [Builtin functions](docs/functions.md) — `priority`, `race`, `classify`, `limit`, and others
- [API compatibility](docs/api-compatibility.md) · [Observability](docs/observability.md)
- [Examples index](docs/examples.md) — links into the cookbook and `docs/examples/*.conf` files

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