---
layout: home
title: "lmux — Your AI infrastructure. One endpoint."
titleTemplate: false
description: lmux is a programmable LLM gateway. Route inference across your GPUs, local machines and cloud providers with a programmable configuration language.
hero:
  text: Your AI infrastructure.<br>One endpoint.
  tagline: Route inference across your GPUs, local machines and cloud providers with a programmable configuration language.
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
  - title: Fail over without client changes
    details: Clients keep one model name. lmux tries the next upstream when a machine is offline, overloaded, or still loading a model.
    icon: '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 12h16M13 5l7 7-7 7"/></svg>'
  - title: Homelab-shaped defaults
    details: Prefer a gaming PC or Mac, spread work across GPUs, skip cold loads with loaded(), and fall back to a cloud API key when you choose.
    icon: '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/></svg>'
  - title: Declarative routing language
    details: Composable expressions—priority, healthy, loaded, classify, limit, and more. A programmable alternative to LiteLLM, not a feature-for-feature replacement.
    icon: '<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 19h6v-6H4v6zM14 19h6v-10h-6v10zM4 5h6V3H4v2zM14 13h6v-2h-6v2z"/></svg>'
---

<div class="github-only">

# lmux

**Hosted documentation:** [lmux.sh](https://lmux.sh)

lmux is a programmable LLM gateway—one OpenAI-compatible endpoint for local GPUs and cloud APIs. Markdown in this folder is the source for [lmux.sh](https://lmux.sh); start with [getting-started.md](getting-started.md) on GitHub or [Get started](https://lmux.sh/getting-started) on the web.

```conf
public model assistant = priority(
    healthy(ollama["qwen2.5:7b"], 10s),
    openai["gpt-4o-mini"],
)
```

</div>