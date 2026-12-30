<template>
  <pre class="hero-config" aria-label="Example lmux routing configuration"><code><span class="hl-kw">upstream</span> <span class="hl-up">ollama</span> {
    <span class="hl-mem">baseurl</span> = <span class="hl-str">"http://host.docker.internal:11434/v1"</span>
    <span class="hl-mem">apikey</span> = <span class="hl-str">""</span>
}

<span class="hl-kw">upstream</span> <span class="hl-up">openai</span> {
    <span class="hl-mem">baseurl</span> = <span class="hl-str">"https://api.openai.com/v1"</span>
    <span class="hl-mem">apikey</span> = <span class="hl-env">env.OPENAI_API_KEY</span>
}

<span class="hl-kw">public</span> <span class="hl-kw">model</span> <span class="hl-name">assistant</span> = <span class="hl-fn">priority</span>(
    <span class="hl-fn">healthy</span>(ollama[<span class="hl-str">"qwen2.5:7b"</span>], <span class="hl-num">10s</span>),
    openai[<span class="hl-str">"gpt-4o-mini"</span>],
)</code></pre>
</template>

<style scoped>
.hero-config {
  margin: 0;
  padding: 1rem 1.1rem;
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  line-height: 1.55;
  text-align: left;
  border-radius: 12px;
  border: 1px solid var(--vp-c-divider);
  background: var(--vp-code-block-bg);
  color: var(--vp-code-block-color);
  overflow-x: auto;
  box-shadow: var(--vp-shadow-3);
  max-width: 100%;
}

@media (min-width: 640px) {
  .hero-config {
    font-size: 0.78rem;
    padding: 1.15rem 1.25rem;
  }
}

.hl-kw {
  color: #569cd6;
  font-weight: 600;
}
.hl-up {
  color: #4ec9b0;
}
.hl-mem {
  color: #9cdcfe;
}
.hl-fn {
  color: #dcdcaa;
}
.hl-str {
  color: #ce9178;
}
.hl-env {
  color: #b5cea8;
}
.hl-name {
  color: #4fc1ff;
}
.hl-num {
  color: #b5cea8;
}

.dark .hero-config {
  border-color: var(--vp-c-divider);
}
</style>