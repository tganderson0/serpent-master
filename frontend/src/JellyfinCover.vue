<script setup lang="ts">
import { ref, watch } from 'vue'
import { jellyfinCoverURL } from './jellyfinApi'

const props = withDefaults(defineProps<{ id: string; kind: 'song' | 'playlist'; available?: boolean }>(), { available: true })
const failed = ref(false)
watch(() => props.id, () => { failed.value = false })
</script>

<template>
  <span aria-hidden="true" class="jellyfin-cover">
    <span class="jellyfin-cover-placeholder">{{ kind === 'playlist' ? '≡' : '♪' }}</span>
    <img v-if="available && !failed" class="jellyfin-cover-image" :src="jellyfinCoverURL(id)"
      alt="" loading="lazy" decoding="async" @error="failed = true">
  </span>
</template>

<style scoped>
@reference "./style.css";

.jellyfin-cover {
  @apply relative grid aspect-square shrink-0 place-items-center overflow-hidden rounded-md bg-slate-200 text-slate-600 dark:bg-slate-800 dark:text-slate-300;
}

.jellyfin-cover-placeholder {
  @apply text-xl leading-none;
}

.jellyfin-cover-image {
  @apply absolute inset-0 block size-full object-cover;
}
</style>
