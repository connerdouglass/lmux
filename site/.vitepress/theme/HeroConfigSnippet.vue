<script setup lang="ts">
import snippet from "./hero-snippet.html?raw";
</script>

<template>
  <div
    class="hero-config-wrap vp-code language-conf vp-adaptive-theme"
    v-html="snippet"
  />
</template>