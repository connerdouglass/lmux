<script setup lang="ts">
import DefaultTheme from "vitepress/theme";
import HeroConfigSnippet from "./HeroConfigSnippet.vue";
import HeroKicker from "./HeroKicker.vue";
import HeroWordmark from "./HeroWordmark.vue";
import HomeArchitecture from "./HomeArchitecture.vue";
import HomeAudiences from "./HomeAudiences.vue";

const DefaultLayout = DefaultTheme.Layout;
</script>

<template>
  <DefaultLayout>
    <template #home-hero-info-before>
      <HeroWordmark />
    </template>
    <template #home-hero-info-after>
      <HeroKicker />
    </template>
    <template #home-hero-image>
      <HeroConfigSnippet />
    </template>
    <template #home-hero-after>
      <HomeArchitecture />
      <HomeAudiences />
    </template>
  </DefaultLayout>
</template>