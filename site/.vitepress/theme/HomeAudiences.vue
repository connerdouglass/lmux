<template>
  <section class="home-audiences" aria-labelledby="home-audiences-heading">
    <div class="home-audiences__inner home-shell">
      <h2 id="home-audiences-heading" class="home-section-title">Who it's for</h2>
      <div class="home-audiences__grid">
        <a class="home-audience-card" href="/cookbook#recipe-2-—-load-balance-multiple-gpus">
          <h3>Homelab enthusiasts with multiple GPU machines</h3>
          <p>
            Spread chat traffic across gaming PCs and home servers with
            <code>random()</code> and <code>healthy()</code>—no per-app endpoint list.
          </p>
          <span class="home-audience-card__cta">See recipe →</span>
        </a>
        <a class="home-audience-card" href="/cookbook#recipe-1-—-prefer-local-inference-with-cloud-fallback">
          <h3>Developers running autonomous AI agents around the clock</h3>
          <p>
            Keep agents on one model name; <code>priority()</code> and <code>healthy()</code> fail
            over when a box reboots or Ollama is down.
          </p>
          <span class="home-audience-card__cta">See recipe →</span>
        </a>
        <a class="home-audience-card" href="/cookbook#recipe-1-—-prefer-local-inference-with-cloud-fallback">
          <h3>Small businesses reducing cloud inference costs</h3>
          <p>
            Try local GPUs first and spend on cloud only when homelab capacity cannot serve the
            request.
          </p>
          <span class="home-audience-card__cta">See recipe →</span>
        </a>
        <a class="home-audience-card" href="/cookbook#recipe-6-—-keep-potentially-sensitive-data-local">
          <h3>Privacy-conscious users who want explicit control over where requests go</h3>
          <p>
            Use <code>classify()</code> and local-only public models so sensitive prompts never
            leave your LAN by default.
          </p>
          <span class="home-audience-card__cta">See recipe →</span>
        </a>
      </div>
    </div>
  </section>
</template>