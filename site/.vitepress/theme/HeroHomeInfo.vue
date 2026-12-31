<script setup lang="ts">
import { useData, withBase } from "vitepress";

const { frontmatter } = useData();
const hero = frontmatter.value.hero as
  | { text?: string; tagline?: string }
  | undefined;

const logoLight = withBase("/logo-light.svg");
const logoDark = withBase("/logo-dark.svg");
</script>

<template>
  <h1 class="heading">
    <span class="name hero-wordmark">
      <img
        :src="logoLight"
        class="hero-logo light"
        width="238"
        height="100"
        alt="lmux"
      />
      <img
        :src="logoDark"
        class="hero-logo dark"
        width="238"
        height="100"
        alt="lmux"
      />
    </span>
    <span v-if="hero?.text" class="text" v-html="hero.text" />
  </h1>
  <p v-if="hero?.tagline" class="tagline" v-html="hero.tagline" />
</template>