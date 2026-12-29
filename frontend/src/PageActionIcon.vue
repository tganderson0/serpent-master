<script setup lang="ts">
const paths = {
  open: 'M12 5H5v14h14v-7M14 5h5v5m0-5-7 7',
  newPage: 'M13 3H6v18h12V8zm0 0v5h5m-6 3v6m-3-3h6',
  newFolder: 'M3 6h7l2 3h9v11H3zm9 5v6m-3-3h6',
  share: 'M14 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM2 21v-1a5 5 0 0 1 5-5h6a5 5 0 0 1 5 5v1m1-14v6m-3-3h6',
  link: 'M10 13a4 4 0 0 0 6 .5l3.5-3.5a4 4 0 0 0-5.7-5.7l-2 2M14 11a4 4 0 0 0-6-.5L4.5 14a4 4 0 0 0 5.7 5.7l2-2',
  rename: 'm14 5 5 5M4 20l5-1L20 8a2 2 0 0 0-4-4L5 15z',
  archive: 'M4 4h16v4H4zM6 8v12h12V8m-8 4h4',
  restore: 'M4 11a8 8 0 1 1 2 6M4 5v6h6',
  delete: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5m4-5v5',
}

defineProps<{ name: keyof typeof paths }>()
</script>

<template>
  <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor"
    stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="shrink-0">
    <path :d="paths[name]" />
  </svg>
</template>
