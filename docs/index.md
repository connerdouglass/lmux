---
layout: home
title: lmux
titleTemplate: false
description: A programmable LLM gateway for local and cloud inference.
hero:
  name: lmux
  text: A programmable LLM gateway for local and cloud inference.
  tagline: Define how your models are selected, load-balanced, and recovered from failures using a composable, declarative routing language.
  image:
    src: /logo-mark.svg
    alt: lmux
  actions:
    - theme: brand
      text: Get started
      link: /getting-started
    - theme: alt
      text: Routing cookbook
      link: /cookbook
    - theme: alt
      text: View on GitHub
      link: https://github.com/connerdouglass/lmux
features:
  - icon: 🏠
    title: Homelab-first routing
    details: Prefer a gaming PC or Mac, fall back to cloud APIs, spread load across GPUs, and skip nodes that are still loading a model—all in config, not code.
  - icon: 🔀
    title: One stable model name
    details: Clients speak the OpenAI API to lmux. You expose public model names; lmux picks the upstream, rewrites the model field, and tries the next candidate when one fails.
  - icon: 📐
    title: Declarative, not imperative
    details: Composable expressions—priority, healthy, loaded, classify, and more—replace piles of proxy rules. A programmable alternative to LiteLLM, not a feature-for-feature replacement.
---

## Routing in a few lines

Hybrid setups need more than a static upstream URL. This is the shape of an lmux config:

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

[`priority`](/functions#routing-combinators) tries local inference when health checks pass, then cloud. Dig into the [cookbook](/cookbook) for multi-GPU, `loaded`, overrides, and keeping sensitive traffic local.