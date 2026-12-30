# lmux

lmux is an OpenAI-compatible model router. It sits in front of one or more upstream providers, exposes a small set of public model names, and decides which backend should handle each request.

You describe that routing in a configuration file. Upstreams are OpenAI-style HTTP APIs such as OpenAI itself or a local Ollama server. Public models are expressions built from those upstreams and a handful of combinators: try backends in order, shuffle them, race them, or skip a backend that recently failed a health check.

Clients talk to lmux the same way they would talk to OpenAI:

- `GET /v1/models`
- `GET /v1/models/{model}`
- `POST /v1/chat/completions`

The server listens on `0.0.0.0:9991`. Streaming responses are forwarded as server-sent events.

## Quick start

Create `lmux.conf`:

```conf
upstream ollama {
    baseurl = "http://localhost:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model assistant = priority(
    ollama["qwen3.5"],
    openai["gpt-6-luna"],
)
```

Then validate and run it:

```sh
export OPENAI_API_KEY=sk-...

lmux validate
lmux serve
```

Both commands read `lmux.conf` by default. Pass `--config` to use another file:

```sh
lmux serve --config ./some/other/file.conf
```

`validate` parses and compiles the file, then prints the environment variables it needs. `serve` loads the same file, starts health checks, and begins accepting requests.

Logs go to stderr. The default level is `info`. Use `--log-level` or `LMUX_LOG_LEVEL` to choose `debug`, `info`, `warn`, or `error`. Use `--log-format json` or `LMUX_LOG_FORMAT=json` for JSON logs.

```sh
lmux serve --log-level debug
lmux serve --log-level warn --log-format json
```

## Configuration language

A config file is a list of declarations. Declaration order does not matter: models may refer to names defined later in the file. Comments start with `#` or `//`.

### Upstreams

An upstream is a named OpenAI-compatible API:

```conf
upstream ollama {
    baseurl = "http://localhost:11434"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com"
    apikey = env.OPENAI_API_KEY
}
```

`baseurl` is required and must be an `http` or `https` URL with a hostname. `apikey` is optional. When it is set, lmux sends it as `Authorization: Bearer …`. Use `env.NAME` to read a value from the environment so secrets stay out of the file.

Refer to a model on an upstream with `upstream["model-name"]`. Quote the model name when it contains characters such as `.` or `:`.

### Models

A model binds a name to an expression. Prefix the declaration with `public` to expose it through the HTTP API. Private models are useful as reusable building blocks:

```conf
model local = ollama["qwen3.5"]
model remote = openai["gpt-6-luna"]

public model assistant = priority(local, remote)
```

Expressions can be:

- an upstream model, such as `ollama["qwen3.5"]`
- a named model, such as `local`
- a function call, such as `priority(local, remote)`
- a string, number, duration, boolean, environment variable, or request field
- a map of string keys to values

### Maps

A map groups values under string keys:

```conf
{
    "key" => value,
    "another" => value,
}
```

Keys must be quoted strings. Values can be any expression, including nested maps, models, and function calls. Trailing commas are allowed, and `{}` is an empty map. Duplicate keys are a compile error.

### Routing functions

| Function | Behavior |
| --- | --- |
| `priority(models...)` | Tries models in the order written. The first successful response wins. |
| `random(models...)` | Shuffles the models, then tries them in that order. |
| `race(models...)` | Invokes every model at once. The first model to return response tokens wins, and the others are cancelled. |
| `loaded(models...)` | Returns the first model that is already loaded in memory on its upstream. |
| `healthy(model, interval)` | Periodically pings `model` and treats it as unavailable while the last check failed. A failed invoke also marks the model unhealthy until a later ping succeeds. |
| `if(condition, then, else)` | Returns `then` when `condition` is true, otherwise `else`. Both branches must have the same type. |
| `override(model, values)` | Sends `model` a request whose JSON payload has the keys in `values` replaced or added. |
| `match(key, cases)` | Returns the value in `cases` whose key equals `key`. Every case must have the same type. |
| `classify(classifier, rules, fallback?)` | Asks `classifier` which rule best matches the conversation, then serves the request with that rule's model. |

`priority`, `random`, `race`, and `loaded` require at least one model. `healthy` takes a model and a duration such as `500ms`, `10s`, `1m`, or `1h`. `if` takes a boolean and two values of the same type; that type is also the type of the result. Boolean literals are `true` and `false`. `override` takes a model and a map of request fields. Map values may be strings, numbers, booleans, or nested maps. `request.endpoint` is the current request path, such as `/v1/chat/completions`. Expressions that do not depend on the request are resolved when the config is loaded.

`loaded` asks an Ollama upstream for its running models with `GET /api/ps`, trimming a trailing `/v1` from `baseurl` first. If that endpoint returns `404`, the model is treated as loaded so cloud providers stay eligible.

`classify` sends the conversation to the classifier with a system prompt that lists the rule labels and asks for exactly one of them. If the classifier fails or returns a label that is not in the map, the optional fallback model serves the request.

When a candidate fails, the combinator moves on to the next option. A request fails only after every candidate has failed.

## Examples

Prefer a local machine, then fall back to a cloud model:

```conf
public model assistant = priority(
    ollama["qwen3.5"],
    openai["gpt-6-luna"],
)
```

Spread load across two local GPUs, then fall back:

```conf
public model assistant = priority(
    random(
        gpu-nvidia["qwen3.5"],
        gpu-amd["qwen3.5"],
    ),
    openai["gpt-6-luna"],
)
```

Race two local backends so the faster one answers, then fall back through a laptop and a cloud model:

```conf
public model junior-engineer = priority(
    race(
        gpu-nvidia["qwen3.5"],
        gpu-amd["qwen3.5"],
    ),
    laptop["qwen3.5"],
    openai["gpt-6-luna"],
)
```

Prefer a local model only when it is already loaded, otherwise fall through:

```conf
public model assistant = priority(
    loaded(
        gpu-nvidia["qwen3.5"],
        gpu-amd["qwen3.5"],
    ),
    openai["gpt-6-luna"],
)
```

Keep a cached health status for a backend and refresh it every 10 seconds:

```conf
public model local = healthy(ollama["qwen3.5"], 10s)
```

Route by the kind of work in the conversation:

```conf
public model assistant = classify(
    classifier,
    {
        "routine administrative tasks" => junior-local,
        "software development" => senior-engineer,
        "complex architectural decisions" => staff-engineer,
    },
    senior-engineer,
)
```

Route by request path:

```conf
public model routed = match(
    request.endpoint,
    {
        "/v1/responses" => staff-engineer,
        "/v1/chat/completions" => senior-engineer,
    },
)
```

Force a lower temperature and token limit on the way upstream:

```conf
public model precise = override(
    openai["gpt-6-luna"],
    {
        "temperature" => 0.2,
        "max_tokens" => 1024,
    },
)
```

## Docker

```sh
docker build -t lmux .
docker run --rm -p 9991:9991 \
  -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  lmux
```

The image runs `serve` by default and reads `/lmux.conf`. Pass another command or `--config` after the image name when needed:

```sh
docker run --rm -v "$PWD/lmux.conf:/lmux.conf:ro" lmux validate
docker run --rm -p 9991:9991 \
  -v "$PWD/lmux.conf:/lmux.conf:ro" \
  -e OPENAI_API_KEY \
  -e LMUX_LOG_LEVEL=debug \
  lmux
```

## Request handling

lmux uses the `model` field in the incoming JSON body to choose a public model. Before forwarding the request, it rewrites that field to the upstream model name, drops hop-by-hop headers, and replaces the caller's `Authorization` and `Cookie` headers with the upstream API key. `override` can replace or add other JSON fields on the request sent to a specific backend.

If the requested public model does not exist, the API returns `404`. If every candidate fails, lmux returns an OpenAI-style error whose status reflects the failures, such as `429` when every backend was rate limited or `503` when none were available.

## License

lmux is licensed under the [Apache License, Version 2.0](LICENSE).
