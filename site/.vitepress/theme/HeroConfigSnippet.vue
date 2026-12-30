<script setup lang="ts">
import snippet from "./hero-snippet.html?raw";
</script>

<template>
  <div class="hero-config-wrap language-conf vp-adaptive-theme" v-html="snippet" />
</template>

<style scoped>
.hero-config-wrap {
  width: 100%;
  text-align: left;
}

.hero-config-wrap :deep(pre) {
  margin: 0;
  padding: 1rem 1.1rem;
  border-radius: 12px;
  border: 1px solid var(--vp-c-divider);
  box-shadow: var(--vp-shadow-2);
  overflow-x: auto;
  font-size: 0.72rem;
  line-height: 1.55;
}

@media (min-width: 640px) {
  .hero-config-wrap :deep(pre) {
    font-size: 0.78rem;
    padding: 1.15rem 1.25rem;
  }
}

@media (min-width: 960px) {
  .hero-config-wrap :deep(pre) {
    font-size: 0.82rem;
  }
}
</style>