<script setup lang="ts">
import { computed } from "vue";
import { useData } from "vitepress";

const { isDark } = useData();
const src = computed(() =>
  isDark.value ? "/architecture-dark.svg" : "/architecture-light.svg",
);
</script>

<template>
  <section class="home-architecture" aria-labelledby="home-architecture-heading">
    <div class="home-architecture__inner">
      <h2 id="home-architecture-heading" class="home-section-title">Architecture</h2>
      <div class="home-architecture__frame">
        <img
          :src="src"
          width="900"
          height="400"
          alt="Clients connect to lmux, which routes inference to local GPUs and cloud APIs."
          loading="lazy"
          decoding="async"
        />
      </div>
      <p class="home-architecture__caption">
        Applications are decoupled from the physical machines and providers running inference.
      </p>
    </div>
  </section>
</template>