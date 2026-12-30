# Inference routing cookbook

Practical recipes for hybrid setups: a gaming PC or two, a laptop, and maybe a cloud API key. Each recipe below states the problem, gives a complete config, and explains what happens when things work and when they do not.

For syntax details see [configuration.md](configuration.md) and [functions.md](functions.md). Copy-paste configs for testing live under [examples/](examples/).

## Before you combine recipes

**When lmux can still try another backend.** Upstream models treat any HTTP status outside 2xx as a failed invoke before a response body is returned (`upstream/openai.go`). Combinators such as `priority`, `random`, and `loaded` then move to the next candidate. The same applies when the upstream connection fails or times out before a response arrives, when `healthy` skips an unhealthy wrapper (`ErrUnhealthy`), when `loaded` finds no loaded candidate (`ErrNotLoaded`), or when `classify` cannot pick a rule and no fallback is configured.

**When lmux cannot switch backends.** Once a candidate’s invoke succeeds (HTTP 2xx), lmux returns that response to the client. For non-streaming completions it copies the body; for streaming (`Content-Type: text/event-stream`) it forwards chunks until EOF or a read/write error (`server.go` `serveModel` / `streamResponse`). There is no mid-stream failover. If the connection drops partway through, the client sees a partial stream and lmux logs `stream interrupted`; it does not call the next entry in `priority`.

**`race` and the first token.** `race` waits until a winner has returned at least one byte of response body (`awaitFirstToken` in `routing/func_race.go`) before declaring a winner and cancelling losers. If every racer errors or returns an empty body before the first byte, `race` fails and an outer `priority` can try the next option. After the first byte, behaviour matches other combinators: no fallback for the rest of the stream.

**`classify` is two steps.** Classification uses a separate non-streaming chat completion against the classifier model (`routing/chat.go` sets `"stream": false`). The user’s request (including streaming) is then sent once to the chosen rule model or fallback. Classifier failures do not stream to the client; they either select the fallback or fail the request before the main completion starts.

## Recipe 1 — Prefer local inference with cloud fallback

**Problem.** You want free local inference when the PC is on, but chats should still work when Ollama is stopped or returns errors.

**Benefit.** One stable public name; cloud spend only when local is unavailable.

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
    ollama["qwen2.5:7b"],
    openai["gpt-4o-mini"],
)
```

| Case | What happens |
| --- | --- |
| Normal | Local Ollama answers; cloud is never contacted. |
| Local down or returns 4xx/5xx | lmux tries cloud with the same user messages. |
| Both fail | OpenAI-style error (often `503` or `429` depending on upstream statuses). |
| Streaming | Failover applies only until a backend returns 2xx; after that the stream is pinned to that backend. |

**Tradeoff.** Every message hits local first, so a slow but “up” local server delays cloud fallback until local returns an error status (not until slow first token—once local returns 200, you are on local for the whole response).

## Recipe 2 — Load-balance multiple GPUs

**Problem.** You run the same model on two machines (for example NVIDIA and AMD boxes) and want work spread across them instead of always hammering one host.

**Benefit.** `random` shuffles GPU order per request, then tries each until one succeeds—rough load spreading with automatic failover to the other GPU and then cloud.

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
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    openai["gpt-4o-mini"],
)
```

| Case | What happens |
| --- | --- |
| Normal | One GPU is chosen at random for this request; if it returns 2xx, that GPU serves the completion. |
| First GPU errors | lmux tries the second GPU in the shuffled order without the client retrying. |
| Both GPUs error | Cloud fallback runs. |
| Streaming | Order is chosen before streaming starts; no switch mid-stream. |

**Tradeoff.** This is probabilistic load balancing, not strict per-GPU concurrency limits or queueing. Two hot GPUs can still skew random over short windows. For “fastest GPU wins” on each prompt, see `race` in [functions.md](functions.md) (higher simultaneous load on both GPUs).

## Recipe 3 — Avoid expensive model swapping (`loaded`)

**Problem.** Loading a large model into VRAM takes minutes. You want to use whichever local copy is already resident, and only pay the swap cost when nothing is loaded.

**Benefit.** `loaded` picks the first upstream that reports the model in Ollama’s process list (`GET /api/ps`); if none are loaded, the chain continues to cloud (or another model).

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
    openai["gpt-4o-mini"],
)
```

| Case | What happens |
| --- | --- |
| Normal | Request goes to the first listed GPU that already has `qwen2.5:7b` in `/api/ps`. |
| Nothing loaded locally | `loaded` fails with `ErrNotLoaded`; cloud serves the request. |
| `/api/ps` unreachable on a GPU | That candidate is skipped with a logged warning; other candidates are still checked. |
| Streaming | Backend is selected before the completion is forwarded; no change mid-stream. |

**Tradeoff.** Non-Ollama upstreams (including cloud) return `404` on `/api/ps` and are treated as **always loaded** (`upstream/openai.go`). Do not place a cloud model *inside* `loaded(...)` if you intended “only when loaded in VRAM”—put cloud *after* `loaded` in `priority`, as above. Listing cloud inside `loaded` would make it always eligible and defeat the purpose.

## Recipe 4 — Model-specific parameter overrides

**Problem.** Clients send one temperature and token limit, but your cheap local model needs a higher cap and your cloud model should stay deterministic.

**Benefit.** `override` rewrites JSON fields on the forwarded request so each backend gets appropriate parameters without changing client code.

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
    local-chat,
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
| Normal | Local requests get `temperature` 0.7 and `max_tokens` 4096; cloud gets 0.2 and 1024. |
| Local fails | Cloud request still receives the cloud overrides. |
| Invalid JSON body | `override` fails at invoke time before any upstream is called. |
| Streaming | Overrides apply to the outbound request before streaming begins; they do not change mid-stream. |

**Tradeoff.** Overrides replace top-level JSON keys only for that invoke path. They do not merge nested objects field-by-field beyond what `json.Marshal` produces for each value.

## Recipe 5 — Classify requests by complexity

**Problem.** Small prompts should stay on a fast local model; harder coding or architecture work should use a larger model (local or cloud).

**Benefit.** One public `assistant` name; a classifier picks a backend per conversation content.

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

model classifier = ollama["qwen2.5:7b"]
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
| Normal | Classifier receives system prompt + user messages (non-streaming), returns one label; that rule’s model handles the real request. |
| Classifier errors or unknown label | Fallback `senior` handles the request. |
| Chosen model fails | No automatic re-classification; invoke fails unless you wrap rules in `priority(...)`. |
| Streaming | User streaming applies only to the final model invoke, not to classification. |

**Tradeoff.** Classification adds latency equal to one extra completion and can mis-label. Wrong labels send work to the wrong cost or capability tier. The fallback is also a policy choice: here `senior` is local, but `architect` is cloud when the label matches.

## Recipe 6 — Keep potentially sensitive data local

**Problem.** Message content should not be sent to cloud APIs when you can avoid it—but you still want a single public model name for clients.

**Benefit.** All models that observe conversation text (classifier, rule targets, and fallback) stay on local upstreams for the `assistant-private` route below.

```conf
upstream ollama {
    baseurl = "http://127.0.0.1:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

model classifier = ollama["qwen2.5:7b"]
model junior = ollama["phi3:mini"]
model senior = ollama["qwen2.5:7b"]

# Local-only route: classifier, rules, and fallback all use ollama upstreams.
public model assistant-private = classify(
    classifier,
    {
        "routine administrative tasks" => junior,
        "software development" => senior,
    },
    senior,
)

# Stricter pattern: no classifier—cloud is simply not in the expression.
public model local-only = priority(
    ollama["qwen2.5:7b"],
    ollama["phi3:mini"],
)
```

| Case | What happens |
| --- | --- |
| Normal (`assistant-private`) | Classifier and completion stay on Ollama; cloud is never called. |
| Classifier fails (`assistant-private`) | Fallback `senior` is still local. |
| `local-only` | Only local models; if both fail, the request errors with no cloud leakage. |
| Streaming | Same pinning rules; sensitive content is not sent to cloud after 2xx from a local backend. |

**Honest limits (not a security guarantee).**

- **Misclassification** can still send content to a more capable local model than you intended; it does not by itself send data to cloud if every candidate is local.
- **A cloud fallback on classify** would send the full user messages to cloud when classification fails. The `assistant-private` config above avoids that by using a local fallback. If you reuse Recipe 5’s fallback to a cloud model, a classifier outage leaks content to cloud.
- **Recipe 1–3 style configs** send the full conversation to whichever backend answers, including cloud.
- **Operators and logs** can still see traffic on the lmux host. This recipe only addresses routing to upstream APIs.
- **Clients** must call `assistant-private` or `local-only`, not a route that includes cloud.

For minimum surprise, expose a separate public name for cloud (`assistant-cloud`) and keep sensitive clients on `assistant-private` or `local-only`.

## Optional building blocks (from the old examples list)

These patterns are not separate “recipes” but combine well with the above:

- **`healthy(model, interval)`** — Skip backends that fail periodic pings or retryable invoke errors until the next successful ping. Wrap local models before cloud in `priority`. First health state is updated on startup ping; see [functions.md](functions.md).
- **`race(...)`** — Lowest latency local when you accept hitting every racer with the same prompt until the first byte returns.

Config snippets for compose and health-wrapped local priority live in [examples/](examples/).