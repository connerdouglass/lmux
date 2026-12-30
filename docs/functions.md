# Builtin functions

When a routing combinator tries a candidate and that candidate fails, lmux moves on to the next option. A request fails only after every candidate has failed.

## Routing combinators

| Function | Behavior |
| --- | --- |
| `priority(models...)` | Tries models in the order written. The first successful response wins. |
| `random(models...)` | Shuffles the models, then tries them in that order. |
| `race(models...)` | Invokes every model at once. The first model to return response tokens wins; the others are cancelled. |
| `loaded(models...)` | Returns the first model that is already loaded in memory on its upstream. |
| `healthy(model, interval)` | Periodically pings `model` and treats it as unavailable while the last check failed. A failed invoke can also mark the model unhealthy until a later ping succeeds. |
| `if(condition, then, else)` | Returns `then` when `condition` is true, otherwise `else`. Both branches must have the same type. |
| `override(model, values)` | Sends `model` a request whose JSON payload has the keys in `values` replaced or added. Map values may be strings, numbers, booleans, or nested maps. |
| `match(key, cases)` | Returns the value in `cases` whose key equals `key`. Every case must have the same type. |
| `classify(classifier, rules, fallback?)` | Asks `classifier` which rule best matches the conversation, then serves the request with that rule's model. |
| `label(name, model)` | Attaches a label used in logs and metrics for the wrapped model. |

`priority`, `random`, `race`, and `loaded` require at least one model. `healthy` requires a positive duration. `classify` requires at least one rule; an optional third argument is the fallback model when classification fails or returns an unknown label.

## Logical helpers

| Function | Behavior |
| --- | --- |
| `eq(a, b)` | String, number, duration, or boolean equality. |
| `and(conditions...)` | True if every argument is true. |
| `or(conditions...)` | True if any argument is true. |
| `not(condition)` | Boolean negation. |

## Request fields

| Field | Behavior |
| --- | --- |
| `request.endpoint` | The HTTP path of the incoming request (for example `/v1/chat/completions`). |

Only `request.endpoint` is defined today. Because lmux currently proxies chat completions only, endpoint-based routing applies to `/v1/chat/completions` and `/chat/completions`.

## Upstream-specific behavior

**`loaded`** — For each candidate, lmux asks the upstream whether the model is loaded. On Ollama upstreams it calls `GET /api/ps`, trimming a trailing `/v1` from `baseurl` first. If that endpoint returns `404`, the model is treated as loaded so non-Ollama providers stay eligible. Each probe uses a short deadline (5 seconds by default). A model wrapped in `healthy(...)` is skipped entirely while unhealthy, with no upstream probe.

**`classify`** — The classifier receives a system prompt listing the rule labels and must reply with exactly one of them. On failure or an unknown label, the optional fallback model handles the request.

**`healthy`** — Health checks call the wrapped model's ping implementation on the configured interval. Each ping uses a short deadline (5 seconds by default) so a hung upstream cannot stall the health loop. While unhealthy, invokes and loaded probes against the wrapped model are skipped so parent combinators can try the next candidate.