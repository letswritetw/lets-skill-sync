<script setup lang="ts">
// The Let's Skills Sync lockup: the mark, and the wordmark set beside it at
// a cap height of 0.43 × the mark, centred on the caps rather than the image.
// mark-only drops the wordmark where there is no room.
import markSrc from "@/assets/mark.webp";
import word from "@/assets/wordmark.webp";
import wordDark from "@/assets/wordmark-dark.webp";
import { scheme } from "@/lss";

withDefaults(defineProps<{ size?: number; markOnly?: boolean }>(), { size: 30 });
</script>

<template>
  <span class="logo" :style="{ '--logo': size + 'px' }" role="img" aria-label="Let's Skills Sync">
    <img class="logo-mark" :src="markSrc" alt="" />
    <img v-if="!markOnly" class="logo-word" :src="scheme === 'dark' ? wordDark : word" alt="" />
  </span>
</template>
