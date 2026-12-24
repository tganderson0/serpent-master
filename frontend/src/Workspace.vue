<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Editor from './Editor.vue'
import {
  createFolder, createPage, loadPage, loadWorkspace, WorkspaceError,
  type Folder, type Page, type PageSummary,
} from './workspaceApi'

const route = useRoute()
const router = useRouter()
const folders = ref<Folder[]>([])
const pages = ref<PageSummary[]>([])
const activeFolder = ref<string | null>(null)
const currentPage = ref<Page | null>(null)
const loading = ref(true)
const loadingPage = ref(false)
const signedOut = ref(false)
const workspaceError = ref('')
const pageError = ref('')
const createError = ref('')
const creating = ref<'folder' | 'page' | null>(null)
const name = ref('')
const busy = ref(false)
const pageId = computed(() => typeof route.params.pageId === 'string' ? route.params.pageId : '')
const visiblePages = computed(() => pages.value
  .filter((page) => page.folder_id === activeFolder.value)
  .sort((a, b) => a.title.localeCompare(b.title)))

const folderRows = computed(() => {
  const children = new Map<string | null, Folder[]>()
  for (const folder of folders.value) {
    const siblings = children.get(folder.parent_id) ?? []
    siblings.push(folder)
    children.set(folder.parent_id, siblings)
  }
  const rows: { folder: Folder; depth: number; path: string }[] = []
  function visit(parent: string | null, depth: number, prefix: string) {
    const siblings = children.get(parent) ?? []
    for (const folder of siblings.sort((a, b) => a.name.localeCompare(b.name))) {
      const path = prefix ? `${prefix} / ${folder.name}` : folder.name
      rows.push({ folder, depth, path })
      visit(folder.id, depth + 1, path)
    }
  }
  visit(null, 0, '')
  return rows
})

const workspaceRequest = new AbortController()
onMounted(async () => {
  try {
    const workspace = await loadWorkspace(workspaceRequest.signal)
    folders.value = workspace.folders ?? []
    pages.value = workspace.pages ?? []
  } catch (cause) {
    if (workspaceRequest.signal.aborted) return
    signedOut.value = cause instanceof WorkspaceError && cause.status === 401
    workspaceError.value = cause instanceof Error ? cause.message : 'Could not load the workspace.'
  } finally {
    loading.value = false
  }
})
onScopeDispose(() => workspaceRequest.abort())

watch([pageId, loading, workspaceError], async ([id, pending, error], _, onCleanup) => {
  if (pending || error || !id) {
    currentPage.value = null
    loadingPage.value = false
    pageError.value = ''
    return
  }

  const request = new AbortController()
  onCleanup(() => request.abort())
  currentPage.value = null
  loadingPage.value = true
  pageError.value = ''
  try {
    const page = await loadPage(id, request.signal)
    if (request.signal.aborted) return
    currentPage.value = page
    activeFolder.value = page.folder_id
  } catch (cause) {
    if (!request.signal.aborted) {
      pageError.value = cause instanceof Error ? cause.message : 'Could not open the page.'
    }
  } finally {
    if (!request.signal.aborted) loadingPage.value = false
  }
}, { immediate: true })

function openCreate(kind: 'folder' | 'page') {
  creating.value = kind
  name.value = ''
  createError.value = ''
}

async function create() {
  if (!creating.value || busy.value || !name.value.trim()) return

  const parent = activeFolder.value ?? undefined
  busy.value = true
  createError.value = ''
  try {
    if (creating.value === 'folder') {
      const folder = await createFolder({ name: name.value, parent_id: parent })
      folders.value.push(folder)
      activeFolder.value = folder.id
    } else {
      const page = await createPage({ title: name.value, folder_id: parent })
      upsertPage(page)
      await router.push({ name: 'workspace', params: { pageId: page.id } })
    }
    creating.value = null
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : 'Could not create the item.'
  } finally {
    busy.value = false
  }
}

function upsertPage({ id, title, folder_id }: PageSummary) {
  const index = pages.value.findIndex((page) => page.id === id)
  if (index < 0) {
    pages.value.push({ id, title, folder_id })
  } else {
    pages.value[index] = { id, title, folder_id }
  }
}

function updatePage(page: Page) {
  upsertPage(page)
  activeFolder.value = page.folder_id
}
</script>

<template>
  <main class="mx-auto max-w-7xl px-4 py-6 sm:px-8">
    <header class="flex items-center justify-between border-b border-slate-200 pb-4">
      <RouterLink to="/" class="font-semibold text-slate-900 hover:underline">Serpentmaster</RouterLink>
      <h1 class="text-sm font-medium text-slate-600">Workspace</h1>
    </header>

    <p v-if="loading" class="mt-6 text-slate-600" role="status">Loading workspace…</p>
    <div v-else-if="workspaceError" class="mt-6" role="alert">
      <p>{{ workspaceError }}</p>
      <RouterLink v-if="signedOut" to="/" class="mt-2 inline-block underline">Sign in</RouterLink>
    </div>

    <div v-else class="grid gap-6 py-4 md:grid-cols-[15rem_minmax(0,1fr)]">
      <aside class="space-y-5 rounded-xl bg-slate-50 p-4 md:self-start" aria-label="Workspace navigation">
        <div>
          <h2 class="text-sm font-semibold">Folders</h2>
          <ul class="mt-2 max-h-64 overflow-auto text-sm">
            <li>
              <button type="button" class="workspace-item" :aria-pressed="activeFolder === null"
                :disabled="busy" @click="activeFolder = null">Workspace root</button>
            </li>
            <li v-for="{ folder, depth, path } in folderRows" :key="folder.id">
              <button type="button" class="workspace-item" :aria-pressed="activeFolder === folder.id"
                :style="{ paddingInlineStart: `${0.5 + Math.min(depth + 1, 6) * 0.6}rem` }"
                :title="path" :disabled="busy" @click="activeFolder = folder.id">{{ folder.name }}</button>
            </li>
          </ul>
        </div>

        <nav aria-label="Pages">
          <h2 class="text-sm font-semibold">Pages</h2>
          <p v-if="visiblePages.length === 0" class="mt-2 text-sm text-slate-600">No pages here yet.</p>
          <ul v-else class="mt-2 max-h-64 overflow-auto text-sm">
            <li v-for="page in visiblePages" :key="page.id">
              <RouterLink :to="{ name: 'workspace', params: { pageId: page.id } }" class="workspace-item">
                {{ page.title }}
              </RouterLink>
            </li>
          </ul>
        </nav>

        <div class="flex flex-wrap gap-2 text-sm">
          <button type="button" class="workspace-button" :disabled="busy" @click="openCreate('folder')">New folder</button>
          <button type="button" class="workspace-button" :disabled="busy" @click="openCreate('page')">New page</button>
        </div>
        <form v-if="creating" class="space-y-2 text-sm" @submit.prevent="create">
          <label for="workspace-name" class="block font-medium">{{ creating === 'folder' ? 'Folder name' : 'Page title' }}</label>
          <input id="workspace-name" v-model="name" required maxlength="120" :disabled="busy"
            class="w-full rounded-md border border-slate-300 bg-white px-2 py-1.5">
          <p v-if="createError" class="text-red-800" role="alert">{{ createError }}</p>
          <div class="flex gap-2">
            <button type="submit" class="workspace-button bg-slate-900 text-white" :disabled="busy || !name.trim()">Create</button>
            <button type="button" class="px-2" :disabled="busy" @click="creating = null">Cancel</button>
          </div>
        </form>
      </aside>

      <section class="min-w-0" aria-label="Page">
        <p v-if="loadingPage" class="p-4 text-slate-600" role="status">Opening page…</p>
        <p v-else-if="pageError" class="p-4 text-red-800" role="alert">{{ pageError }}</p>
        <Editor v-else-if="currentPage" :key="currentPage.id" :page="currentPage" :folders="folderRows"
          @saved="updatePage" />
        <p v-else class="p-4 text-slate-600">Create a page or select one to start writing.</p>
      </section>
    </div>
  </main>
</template>

<style scoped>
@reference "./style.css";

.workspace-item {
  @apply block w-full truncate rounded-md px-2 py-1.5 text-left hover:bg-slate-200;
}

.workspace-item[aria-pressed="true"],
.workspace-item[aria-current="page"] {
  @apply bg-slate-200 font-medium text-slate-950;
}

.workspace-button {
  @apply rounded-md border border-slate-300 px-2 py-1.5 disabled:opacity-60;
}
</style>
