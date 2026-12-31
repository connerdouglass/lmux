---
title: Configuration examples
description: Index of example config snippets and files in docs/examples/.
---

# Configuration examples

Short snippets moved into the **[Inference routing cookbook](cookbook.md)**, which adds failure modes, tradeoffs, streaming behaviour, and copy-paste configs under [examples/](examples/).

| Topic | Cookbook section |
| --- | --- |
| Local then cloud | [Recipe 1](cookbook.md#recipe-1--prefer-local-inference-with-cloud-fallback) |
| Multi-GPU load spread | [Recipe 2](cookbook.md#recipe-2--load-balance-multiple-gpus) |
| Skip cold local loads | [Recipe 3](cookbook.md#recipe-3--avoid-expensive-model-swapping-loaded) |
| Per-backend parameters | [Recipe 4](cookbook.md#recipe-4--model-specific-parameter-overrides) |
| Task-based routing | [Recipe 5](cookbook.md#recipe-5--classify-requests-by-complexity) |
| Keep data local | [Recipe 6](cookbook.md#recipe-6--keep-potentially-sensitive-data-local) |

Standalone `.conf` files for `lmux validate --config` live in [docs/examples/](examples/).