<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Editor from './Editor.vue'
import { setThemePreference } from './theme'
import { loadPage, loadWorkspace, type Folder, type Page, type PageSummary } from './workspaceApi'

const route = useRoute()
const router = useRouter()
const page = ref<Page>()
const pages = ref<PageSummary[]>([])
const folders = ref<{ folder: Folder; path: string }[]>([])
const error = ref('')

type EditorEvent = 'ready' | 'close' | 'unavailable'

function notify(event: EditorEvent) {
  const bridge = (window as Window & {
    webkit?: { messageHandlers?: { serpentmasterEditor?: { postMessage(value: EditorEvent): void } } }
  }).webkit?.messageHandlers?.serpentmasterEditor
  if (bridge) bridge.postMessage(event)
  else if (event === 'close') void router.replace({ name: 'workspace', params: { pageId: route.params.pageId } })
}

function unavailable(message: string) {
  error.value = message
  notify('unavailable')
}

onMounted(async () => {
  const theme = route.query.theme
  if (theme === 'light' || theme === 'dark' || theme === 'system') setThemePreference(theme)

  try {
    const [current, workspace] = await Promise.all([
      loadPage(String(route.params.pageId)),
      loadWorkspace(),
    ])
    if (current.archived || current.access === 'view') {
      unavailable('This page is read-only.')
      return
    }
    const activeFolders = new Map((workspace.folders ?? []).filter(folder => !folder.archived).map(folder => [folder.id, folder]))
    folders.value = [...activeFolders.values()].map(folder => {
      const names = [folder.name]
      const seen = new Set([folder.id])
      let parent = folder.parent_id ? activeFolders.get(folder.parent_id) : undefined
      while (parent && !seen.has(parent.id)) {
        names.push(parent.name)
        seen.add(parent.id)
        parent = parent.parent_id ? activeFolders.get(parent.parent_id) : undefined
      }
      return { folder, path: names.reverse().join(' / ') }
    }).sort((a, b) => a.path.localeCompare(b.path))
    pages.value = workspace.pages ?? []
    page.value = current
  } catch {
    unavailable('Could not open the page editor. Check your connection and sign-in.')
  }
})
</script>

<template>
  <main class="mx-auto max-w-5xl px-3 py-4">
    <Editor v-if="page" :page="page" :pages="pages" :folders="folders" initially-editing
      :embedded="{ autosave: route.query.autosave !== 'false' }" @ready="notify('ready')" @close="notify('close')"
      @startup-error="unavailable('The rich-text editor could not start.')" />
    <p v-else-if="error" role="alert">{{ error }}</p>
    <p v-else role="status">Loading editor…</p>
  </main>
</template>
