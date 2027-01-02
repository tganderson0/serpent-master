<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import BeyondLink from './BeyondLink.vue'
import { beyondUrl, decodePreview } from './dndbeyond'
import { setThemePreference } from './theme'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'

const route = useRoute()
const container = ref<HTMLElement>()
const ready = ref(false)
const url = ref('')
const snapshot = ref<ReturnType<typeof decodePreview>>()
let observer: ResizeObserver | undefined

function send(value: string | number) {
  const bridge = (window as Window & {
    webkit?: { messageHandlers?: { serpentmasterEditor?: { postMessage(value: string | number): void } } }
  }).webkit?.messageHandlers?.serpentmasterEditor
  bridge?.postMessage(value)
}

function receiveReference(event: Event) {
  const { source, encoded } = (event as CustomEvent<{ source: string; encoded: string }>).detail
  url.value = beyondUrl(source)
  snapshot.value = url.value ? decodePreview(encoded) : undefined
  ready.value = true
}

onMounted(() => {
  const theme = route.query.theme
  if (theme === 'light' || theme === 'dark' || theme === 'system') setThemePreference(theme)

  observer = new ResizeObserver(([entry]) => {
    if (ready.value && entry) send(Math.ceil(entry.contentRect.height))
  })
  if (container.value) observer.observe(container.value)
  window.addEventListener('serpentmaster-reference', receiveReference)
  send('ready')
})

onBeforeUnmount(() => {
  observer?.disconnect()
  window.removeEventListener('serpentmaster-reference', receiveReference)
})
</script>

<template>
  <main class="milkdown">
    <div ref="container" class="flow-root">
      <BeyondLink v-if="ready" :url="url" :snapshot="snapshot ?? null" :editing="false" />
    </div>
  </main>
</template>

<style scoped>
.milkdown {
  background: transparent;
  color: inherit;
}
</style>
