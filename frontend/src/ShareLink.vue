<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { redeemShare } from './workspaceApi'

const route = useRoute()
const router = useRouter()
const error = ref('')

watch(() => route.params.token, async (token, _, onCleanup) => {
  if (typeof token !== 'string') return
  error.value = ''
  let current = true
  onCleanup(() => { current = false })
  try {
    const item = await redeemShare(token)
    if (!current) return
    await router.replace(item.kind === 'page'
      ? { name: 'workspace', params: { pageId: item.id } }
      : { name: 'workspace', query: { folder: item.id } })
  } catch (cause) {
    if (current) error.value = cause instanceof Error ? cause.message : 'Could not open this share link.'
  }
}, { immediate: true })
</script>

<template>
  <main class="mx-auto max-w-xl space-y-4 p-6">
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else role="status">Opening shared item…</p>
    <RouterLink v-if="error" :to="{ name: 'workspace' }" class="underline">Back to workspace</RouterLink>
  </main>
</template>
