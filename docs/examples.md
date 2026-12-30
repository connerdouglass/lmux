# Configuration examples

Each example is a complete snippet you can drop into `lmux.conf` (add upstream `baseurl` values that match your environment).

## Prefer local inference, then cloud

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
    ollama["qwen2.5:7b"],
    openai["gpt-4o-mini"],
)
```

## Spread load across two local GPUs, then cloud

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

## Race local backends, then fall back

```conf
upstream gpu-nvidia {
    baseurl = "http://192.168.1.10:11434/v1"
    apikey = ""
}

upstream gpu-amd {
    baseurl = "http://192.168.1.11:11434/v1"
    apikey = ""
}

upstream laptop {
    baseurl = "http://192.168.1.20:11434/v1"
    apikey = ""
}

upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model engineer = priority(
    race(
        gpu-nvidia["qwen2.5:7b"],
        gpu-amd["qwen2.5:7b"],
    ),
    laptop["qwen2.5:7b"],
    openai["gpt-4o-mini"],
)
```

## Use a model only when it is already loaded

Avoids cold-starting a large local model when nothing is in VRAM:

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

## Skip backends that fail health checks

```conf
upstream ollama {
    baseurl = "http://localhost:11434/v1"
    apikey = ""
}

public model local = healthy(ollama["qwen2.5:7b"], 10s)
```

Wrap `healthy(...)` inside `priority(...)` when you have a fallback upstream.

## Route by task with `classify`

```conf
upstream ollama {
    baseurl = "http://localhost:11434/v1"
    apikey = ""
}

model classifier = ollama["qwen2.5:7b"]
model junior = ollama["phi3:mini"]
model senior = ollama["qwen2.5:7b"]

public model assistant = classify(
    classifier,
    {
        "routine administrative tasks" => junior,
        "software development" => senior,
    },
    senior,
)
```

## Tighter generation parameters on one backend

```conf
upstream openai {
    baseurl = "https://api.openai.com/v1"
    apikey = env.OPENAI_API_KEY
}

public model precise = override(
    openai["gpt-4o-mini"],
    {
        "temperature" => 0.2,
        "max_tokens" => 1024,
    },
)
```