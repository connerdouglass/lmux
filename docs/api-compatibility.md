---
title: API compatibility
description: OpenAI-compatible HTTP endpoints supported by lmux today, plus request handling and error behaviour.
---

# API compatibility

lmux implements a subset of the OpenAI HTTP API:

| Endpoint | Notes |
| --- | --- |
| `GET /v1/models` | Lists `public` models from your config. |
| `GET /v1/models/{model}` | Metadata for one public model. |
| `POST /v1/chat/completions` | Non-streaming and streaming (`text/event-stream`) responses are proxied from the chosen upstream. |
| `GET /models`, `GET /models/{model}`, `POST /chat/completions` | Same handlers without the `/v1` prefix. |

**Not supported today:** other OpenAI routes (for example `/v1/embeddings`, `/v1/responses`, `/v1/audio/*`), provider-specific features outside what your upstream exposes, and built-in API keys for lmux itself (upstream keys live in config via `apikey` / `env.*`).

## Request handling

lmux reads the JSON `model` field, selects the matching public model expression, rewrites `model` to the upstream model name, strips hop-by-hop headers, and replaces the caller's `Authorization` and `Cookie` with the upstream API key when configured. Unknown public models return `404`. If every routing candidate fails, the response is an OpenAI-style error (for example `503` when no backend is available, or `429` when backends were rate limited).