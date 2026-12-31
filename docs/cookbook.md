---
title: Inference routing cookbook
description: Copy-paste routing recipes for hybrid homelabs—local and cloud fallback, multi-GPU, loaded, classify, and more.
---

# Inference routing cookbook

Copy-paste configs for hybrid homelabs: gaming PCs, a laptop, optional cloud API. Each recipe states the problem, gives a full config, and what to expect when things work or break. Syntax reference: [configuration.md](configuration.md), [functions.md](functions.md). Matching files live in [examples/](examples/).

## Recipe 1 — Prefer local inference with cloud fallback

**Problem.** You want local inference when the box is up, and cloud when it is not.

**Benefit.** One public model name; cloud spend only when local cannot serve.

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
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

| Case | What happens |
| --- | --- |
| Normal | Local answers; cloud is not used. |
| Ollama stopped (connection refused) | Health marks local down quickly; the next chat tries cloud without a long wait. |
| PC off or LAN drop (TCP never completes) | Without `healthy`, each chat waits up to about **3 seconds** for the connection attempt before cloud runs. Wrapping local in `healthy` skips local while health is down so cloud is tried immediately. |
| Both fail | OpenAI-style error back to the client. |

**Health checks.** On startup, local is treated as down until the first ping succeeds. Each ping is capped at **5 seconds**, including when the server accepts TCP but never sends a response; an unreachable host usually fails in about **3 seconds** on dial. While local is marked down, chats skip straight to cloud; every `10s` a new ping can mark local up again. A failed chat can also mark local down until the next successful ping.

**Tradeoff.** Right after lmux starts, local stays skipped until the first ping finishes—brief cloud-only window even if Ollama is ready. Slow but healthy local still serves the full response once chosen (no mid-stream switch).

## Recipe 2 — Load-balance multiple GPUs

**Problem.** The same model runs on two machines and you want work spread across them.

**Benefit.** Per request, GPU order is shuffled, then tried in that order; cloud is last.

```conf
upstream gpu-nvidia {
    baseurl = "http://192.168.1.10:11434/v1"
    apikey = ""
}

upstream gpu-amd {
    baseurl = "http://192.168.1.11:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model assistant = priority(
    random(
        healthy(gpu-nvidia["qwen2.5:7b"], 10s),
        healthy(gpu-amd["qwen2.5:7b"], 10s),
    ),
    openai["gpt-4o-mini"],
)
```

| Case | What happens |
| --- | --- |
| Normal | One healthy GPU serves the request. |
| One machine off or unreachable | Unhealthy GPU is skipped; the other is tried, then cloud. |
| Both local paths fail | Cloud fallback. |

**Tradeoff.** Same health behaviour as Recipe 1 on each GPU. Probabilistic balancing, not strict quotas. For lowest latency per prompt at the cost of duplicate load, see `race` in [functions.md](functions.md).

## Recipe 3 — Avoid expensive model swapping (`loaded`)

**Problem.** Loading a large model into VRAM takes minutes. Prefer a copy already in memory; if none, you still want a local run to load—not permanent cloud offload.

**Benefit.** Use loaded GPUs first, then any local GPU (which may cold-load), then cloud.

```conf
upstream gpu-nvidia {
    baseurl = "http://192.168.1.10:11434/v1"
    apikey = ""
}

upstream gpu-amd {
    baseurl = "http://192.168.1.11:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model assistant = priority(
    loaded(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    random(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    openai["gpt-4o-mini"],
)
```

| Case | What happens |
| --- | --- |
| Model already in VRAM on a GPU | That GPU serves; no swap. |
| Nothing loaded | `loaded` steps aside; `random` picks a local GPU and Ollama can load the model (you pay swap time once). |
| All local paths fail | Cloud serves. |

**Prefer cloud over waiting (optional).** If empty VRAM should never trigger a local load:

```conf
public model assistant-cloud-when-cold = priority(
    loaded(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    openai["gpt-4o-mini"],
)
```

**Consequence:** While nothing is loaded locally, every request goes to cloud and local GPUs may stay unloaded indefinitely.

**Tradeoff.** Cloud providers do not expose Ollama’s process list; never put cloud *inside* `loaded(...)`—it would always look “loaded.” Put cloud only after local stages in `priority`, as above.

## Recipe 4 — Model-specific parameter overrides

**Problem.** Clients send one temperature and token limit; backends need different values.

**Benefit.** Overrides rewrite JSON fields on the way upstream without client changes.

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

model local-chat = override(
    ollama["qwen2.5:7b"],
    {
        "temperature" => 0.7,
        "max_tokens" => 4096,
    },
)

public model assistant = priority(
    healthy(local-chat, 10s),
    override(
        openai["gpt-4o-mini"],
        {
            "temperature" => 0.2,
            "max_tokens" => 1024,
        },
    ),
)
```

| Case | What happens |
| --- | --- |
| Normal | Local gets 0.7 / 4096; cloud gets 0.2 / 1024. |
| Local unhealthy | Cloud path still uses its overrides. |

**Tradeoff.** Overrides replace top-level JSON keys for that path only.

## Recipe 5 — Classify requests by complexity

**Problem.** Light chat should stay cheap; hard work should use a stronger model (local or cloud).

**Benefit.** One public name; a classifier routes by conversation content.

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

model classifier = ollama["phi3:mini"]
model junior = ollama["phi3:mini"]
model senior = ollama["qwen2.5:7b"]
model architect = openai["gpt-4o"]

public model assistant = classify(
    classifier,
    {
        "routine administrative tasks" => junior,
        "software development" => senior,
        "complex architectural decisions" => architect,
    },
    senior,
)
```

| Case | What happens |
| --- | --- |
| Normal | Classifier runs once (non-streaming), then the chosen rule model handles the user request. |
| Classifier errors or unknown label | Fallback `senior` handles the request. |
| Chosen model fails | Request fails unless you wrap rules in `priority(...)`. |

**Tradeoff.** Extra latency from classification; labels can be wrong. On **one GPU**, `phi3:mini` and `qwen2.5:7b` are different local models—classify can force a VRAM swap between the classifier pass and the answer (same class of problem as Recipe 3). This config uses the small model for both classifier and “junior” routes to limit swaps; dev and fallback use `qwen2.5:7b`. For a single-model box, point classifier, junior, senior, and fallback at the same quoted name.

## Recipe 6 — Keep potentially sensitive data local

**Problem.** Conversation text should not reach cloud APIs when avoidable.

**Benefit.** Classifier, rules, and fallback are all local for `assistant-private`.

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

model classifier = ollama["phi3:mini"]
model junior = ollama["phi3:mini"]
model senior = ollama["qwen2.5:7b"]

public model assistant-private = classify(
    classifier,
    {
        "routine administrative tasks" => junior,
        "software development" => senior,
    },
    senior,
)

public model local-only = priority(
    ollama["qwen2.5:7b"],
    ollama["phi3:mini"],
)
```

| Case | What happens |
| --- | --- |
| `assistant-private` | No cloud upstream in the route; fallback is local. |
| `local-only` | No classifier; no cloud in the expression. |

**Not a security guarantee.** Misclassification can still send content to a heavier local model. A cloud fallback on `classify` would send full messages to cloud when classification fails—avoid that on private routes. Clients must call the local public names, not a cloud-capable route. Logs on the lmux host still see traffic.

Expose a separate cloud-only public name if some clients need it.

## Failover and streaming (all recipes)

- **Before a backend wins:** HTTP error status, connection failure, or timeout on an attempt lets `priority`, `random`, or `loaded` try the next option. `healthy` skips backends marked down. `classify` can use a fallback when routing fails—before the main completion starts.
- **After HTTP success:** That backend owns the response. Streaming is forwarded to the client; there is no mid-stream failover—drops produce a partial stream, not a retry on the next backend.
- **`race`:** Winner is chosen after the first response bytes arrive; losers are cancelled. See [functions.md](functions.md).
- **`classify`:** Classification is always a separate non-streaming call, then the selected model handles the user request (streaming applies only to that second step).

Optional: `extras-healthy-priority.conf` in [examples/](examples/) shows `healthy` without the full recipe narrative.