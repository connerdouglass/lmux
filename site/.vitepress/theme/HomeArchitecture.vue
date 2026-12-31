<script setup lang="ts">
import { computed } from "vue";
import { useData } from "vitepress";

const { isDark } = useData();
const desktopSrc = computed(() =>
  isDark.value ? "/architecture-dark.svg" : "/architecture-light.svg",
);
const mobileSrc = computed(() =>
  isDark.value ? "/architecture-dark-mobile.svg" : "/architecture-light-mobile.svg",
);
</script>

<template>
  <section class="home-architecture" aria-labelledby="home-architecture-heading">
    <div class="home-architecture__inner home-shell">
      <h2 id="home-architecture-heading" class="home-section-title">Architecture</h2>
      <div class="home-architecture__frame">
        <picture>
          <source media="(min-width: 768px)" :srcset="desktopSrc" />
          <img
            class="home-architecture__img"
            :src="mobileSrc"
            width="360"
            height="380"
            alt="Clients connect to lmux, which routes inference to local GPUs and cloud APIs."
            loading="lazy"
            decoding="async"
          />
        </picture>
      </div>
      <p class="home-architecture__caption">
        Applications are decoupled from the physical machines and providers running inference.
      </p>
    </div>
  </section>
</template>