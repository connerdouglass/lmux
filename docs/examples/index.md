---
title: Example config files
description: Standalone lmux.conf snippets matching cookbook recipes, for use with lmux validate.
---

# Example config files

Each file matches a cookbook recipe. Validate with:

```sh
lmux validate --config docs/examples/recipe-01-local-cloud-fallback.conf
```

| File | Cookbook |
| --- | --- |
| [recipe-01-local-cloud-fallback.conf](/examples/recipe-01-local-cloud-fallback.conf) | [Recipe 1](../cookbook.md#recipe-1--prefer-local-inference-with-cloud-fallback) |
| [recipe-02-gpu-load-balance.conf](/examples/recipe-02-gpu-load-balance.conf) | [Recipe 2](../cookbook.md#recipe-2--load-balance-multiple-gpus) |
| [recipe-03-loaded.conf](/examples/recipe-03-loaded.conf) | [Recipe 3](../cookbook.md#recipe-3--avoid-expensive-model-swapping-loaded) |
| [recipe-03-cloud-when-cold.conf](/examples/recipe-03-cloud-when-cold.conf) | [Recipe 3 optional](../cookbook.md#recipe-3--avoid-expensive-model-swapping-loaded) |
| [recipe-04-overrides.conf](/examples/recipe-04-overrides.conf) | [Recipe 4](../cookbook.md#recipe-4--model-specific-parameter-overrides) |
| [recipe-05-classify.conf](/examples/recipe-05-classify.conf) | [Recipe 5](../cookbook.md#recipe-5--classify-requests-by-complexity) |
| [recipe-06-sensitive-local.conf](/examples/recipe-06-sensitive-local.conf) | [Recipe 6](../cookbook.md#recipe-6--keep-potentially-sensitive-data-local) |
| [extras-healthy-priority.conf](/examples/extras-healthy-priority.conf) | Cookbook closing note |

Raw files in this repository: [docs/examples/](https://github.com/connerdouglass/lmux/tree/master/docs/examples) on GitHub.