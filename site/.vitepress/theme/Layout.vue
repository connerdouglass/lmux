<script setup lang="ts">
import DefaultTheme from "vitepress/theme";
import HeroConfigSnippet from "./HeroConfigSnippet.vue";
import HeroWordmark from "./HeroWordmark.vue";

const DefaultLayout = DefaultTheme.Layout;
</script>

<template>
  <DefaultLayout>
    <template #home-hero-info-before>
      <HeroWordmark />
    </template>
    <template #home-hero-image>
      <HeroConfigSnippet />
    </template>
  </DefaultLayout>
</template>