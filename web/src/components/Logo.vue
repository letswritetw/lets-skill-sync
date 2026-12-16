<script setup lang="ts">
// The Let's Skills Sync logo; the square mark alone where there is no room.
import logo from "@/assets/logo.webp";
import logoDark from "@/assets/logo-dark.webp";
import markSrc from "@/assets/mark-256.png";

defineProps<{ mark?: boolean }>();
</script>

<template>
  <img v-if="mark" :src="markSrc" alt="Let's Skills Sync" width="28" height="28" />
  <picture v-else>
    <source :srcset="logoDark" media="(prefers-color-scheme: dark)" />
    <img :src="logo" alt="Let's Skills Sync" width="640" height="200" />
  </picture>
</template>
