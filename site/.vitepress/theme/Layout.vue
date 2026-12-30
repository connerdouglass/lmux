<script setup lang="ts">
import DefaultTheme from "vitepress/theme";
import HeroConfigSnippet from "./HeroConfigSnippet.vue";

const DefaultLayout = DefaultTheme.Layout;
</script>

<template>
  <DefaultLayout>
    <template #home-hero-image>
      <HeroConfigSnippet />
    </template>
  </DefaultLayout>
</template>