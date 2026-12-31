---
title: Configuration reference
description: lmux config syntax—upstreams, models, maps, and validation.
---

# Configuration

For reloading configuration without restarting the process, see [Hot reload](./reload.md).

A config file is a list of declarations. Declaration order does not matter: models may refer to names defined later in the file. Comments start with `#` or `//`.

Validate a file before serving:

```sh
lmux validate
lmux validate --config ./path/to/lmux.conf
```

`validate` parses and compiles the configuration and prints any `env.NAME` variables the file references.

## Upstreams

An upstream is a named OpenAI-compatible HTTP API:

```conf
upstream ollama {
    baseurl = "http://localhost:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}
```

`baseurl` is required and must be an `http` or `https` URL with a hostname. Include `/v1` in the path when the upstream serves the OpenAI API under `/v1` (Ollama and OpenAI do).

`apikey` is optional. When set, lmux sends `Authorization: Bearer …` on upstream requests. Use `env.NAME` to read secrets from the environment.

Upstream HTTP clients use a short TCP dial timeout (3 seconds by default) so unreachable hosts fail over quickly. They do not impose an overall request or response-header timeout on generation calls, so local models may take minutes to load or emit the first token and streams may run arbitrarily long.

Refer to a model on an upstream with `upstream["model-name"]`. The model name must be a quoted string (for example `ollama["qwen2.5:7b"]`, not `ollama[qwen2.5:7b]`).

## Models

A model binds a name to an expression. Prefix the declaration with `public` to expose it through the HTTP API. Private models are reusable building blocks:

```conf
model local = ollama["qwen2.5:7b"]
model remote = openai["gpt-4o-mini"]

public model assistant = priority(local, remote)
```

Expressions can be:

- an upstream model, such as `ollama["qwen2.5:7b"]`
- a named model, such as `local`
- a function call, such as `priority(local, remote)`
- a string, number, duration, boolean, environment variable (`env.NAME`), or request field (`request.endpoint`)
- a map of string keys to values

Boolean literals are `true` and `false`. Duration literals look like `500ms`, `10s`, `1m`, or `1h`.

Expressions that do not depend on the request are resolved when the configuration is loaded. `request.endpoint` is evaluated per request and is only available in request-time expressions (see [Functions](functions.md)).

## Maps

A map groups values under string keys:

```conf
{
    "key" => value,
    "another" => value,
}
```

Keys must be quoted strings. Values can be any expression, including nested maps, models, and function calls. Trailing commas are allowed, and `{}` is an empty map. Duplicate keys are a compile error.