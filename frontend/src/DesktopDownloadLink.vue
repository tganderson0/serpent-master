<script setup lang="ts">
import { desktopWebsitePlatform } from './desktopDownloads'

const visible = Boolean(desktopWebsitePlatform())
</script>

<template>
  <RouterLink v-if="visible" :to="{ name: 'desktop-download' }"
    aria-label="Download desktop app" data-tooltip="Download desktop app"
    class="inline-flex shrink-0 items-center justify-center rounded-md p-2 text-slate-700 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800">
    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
      stroke-linecap="round" stroke-linejoin="round" class="size-5">
      <rect x="3" y="4" width="18" height="13" rx="2" />
      <path d="M12 7v6m-2.5-2.5L12 13l2.5-2.5M12 17v3m-4 0h8" />
    </svg>
  </RouterLink>
</template>
