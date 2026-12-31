<script setup lang="ts">
import { withBase } from "vitepress";

const logoLight = withBase("/logo-light.svg");
const logoDark = withBase("/logo-dark.svg");
</script>

<template>
  <div class="hero-wordmark" aria-hidden="true">
    <img
      :src="logoLight"
      class="hero-logo light"
      width="238"
      height="100"
      alt=""
    />
    <img
      :src="logoDark"
      class="hero-logo dark"
      width="238"
      height="100"
      alt=""
    />
  </div>
</template>