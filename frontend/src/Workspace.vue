<script setup lang="ts">
import ThemeToggle from './ThemeToggle.vue'
import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Editor from './Editor.vue'
import type { HeadingLink } from './headingLinks'
import {
  createFolder, createPage, loadPage, loadWorkspace, WorkspaceError,
  type Folder, type Page, type PageSummary,
} from './workspaceApi'

const route = useRoute()
const router = useRouter()
const folders = ref<Folder[]>([])
const pages = ref<PageSummary[]>([])
const navigatorOpen = ref(true)
const outlineOpen = ref(false)
const headings = ref<HeadingLink[]>([])
const activeHeading = ref<string | null>(null)
const outlineContents = ref<HTMLElement>()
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

watch(pageId, () => {
  outlineOpen.value = false
  headings.value = []
  activeHeading.value = null
})

watch([activeHeading, outlineOpen], ([, open]) => {
  const panel = outlineContents.value
  const link = panel?.querySelector('[aria-current="location"]')
  if (!open || !panel || !link) return

  const panelBounds = panel.getBoundingClientRect()
  const linkBounds = link.getBoundingClientRect()
  if (linkBounds.top < panelBounds.top) {
    panel.scrollTop += linkBounds.top - panelBounds.top
  } else if (linkBounds.bottom > panelBounds.bottom) {
    panel.scrollTop += linkBounds.bottom - panelBounds.bottom
  }
}, { flush: 'post' })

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
  <main class="mx-auto max-w-[90rem] px-4 py-6 sm:px-8">
    <header class="sticky top-0 z-30 flex h-16 items-center justify-between gap-3 border-b border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950">
      <div class="flex flex-wrap items-center gap-3">
        <button v-if="!loading && !workspaceError" type="button"
          class="inline-flex items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800"
          :aria-label="navigatorOpen ? 'Hide navigator' : 'Show navigator'"
          :title="navigatorOpen ? 'Hide navigator' : 'Show navigator'"
          :aria-expanded="navigatorOpen" aria-controls="workspace-navigator"
          @click="navigatorOpen = !navigatorOpen">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" class="size-5">
            <path d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </button>
        <RouterLink to="/" class="font-semibold text-slate-900 dark:text-slate-100 hover:underline">Serpentmaster</RouterLink>
      </div>
      <h1 class="sr-only">Workspace</h1>
      <div class="flex items-center gap-2">
        <RouterLink v-if="!loading && !signedOut" :to="{ name: 'settings' }"
          class="rounded-md px-2 py-1 text-sm font-medium hover:bg-slate-100 dark:hover:bg-slate-800">Settings</RouterLink>
        <ThemeToggle />
        <button v-if="currentPage" type="button"
          class="inline-flex shrink-0 items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800"
          :aria-label="outlineOpen ? 'Hide table of contents' : 'Show table of contents'"
          :title="outlineOpen ? 'Hide table of contents' : 'Show table of contents'"
          :aria-expanded="outlineOpen" aria-controls="page-outline" @click="outlineOpen = !outlineOpen">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" class="size-5">
            <path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01" />
          </svg>
        </button>
      </div>
    </header>

    <p v-if="loading" class="mt-6 text-slate-600 dark:text-slate-400" role="status">Loading workspace…</p>
    <div v-else-if="workspaceError" class="mt-6" role="alert">
      <p>{{ workspaceError }}</p>
      <RouterLink v-if="signedOut" to="/" class="mt-2 inline-block underline">Sign in</RouterLink>
    </div>

    <div v-else class="workspace-layout py-4"
      :class="{ 'navigator-open': navigatorOpen, 'outline-open': outlineOpen }">
      <div id="workspace-navigator" class="workspace-pane navigator-pane" :class="{ 'pane-open': navigatorOpen }"
        :inert="!navigatorOpen" :aria-hidden="!navigatorOpen">
        <div class="min-h-0 min-w-0 overflow-hidden">
          <aside class="space-y-5 rounded-xl bg-slate-50 dark:bg-slate-900 p-4" aria-label="Workspace navigation">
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
              <p v-if="visiblePages.length === 0" class="mt-2 text-sm text-slate-600 dark:text-slate-400">No pages here yet.</p>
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
                class="w-full rounded-md border border-slate-300 dark:border-slate-600 bg-white dark:bg-slate-950 px-2 py-1.5">
              <p v-if="createError" class="text-red-800 dark:text-red-300" role="alert">{{ createError }}</p>
              <div class="flex gap-2">
                <button type="submit" class="workspace-button bg-slate-900 dark:bg-slate-200 text-white dark:text-slate-950" :disabled="busy || !name.trim()">Create</button>
                <button type="button" class="px-2" :disabled="busy" @click="creating = null">Cancel</button>
              </div>
            </form>
          </aside>
        </div>
      </div>

      <div id="page-outline" class="workspace-pane outline-pane" :class="{ 'pane-open': outlineOpen }"
        :inert="!outlineOpen" :aria-hidden="!outlineOpen">
        <div class="min-h-0 min-w-0 overflow-hidden">
          <nav ref="outlineContents" aria-labelledby="outline-heading"
            class="max-h-[75vh] overflow-auto rounded-xl bg-slate-50 dark:bg-slate-900 p-4">
            <h2 id="outline-heading" class="text-sm font-semibold">Table of contents</h2>
            <p v-if="headings.length === 0" class="mt-2 text-sm text-slate-600 dark:text-slate-400">No headings on this page.</p>
            <ol v-else class="mt-2 space-y-0.5 text-sm">
              <li v-for="heading in headings" :key="heading.id">
                <a :href="`#${encodeURIComponent(heading.id)}`"
                  class="block break-words rounded px-2 py-1 hover:bg-slate-200 dark:hover:bg-slate-700"
                  :aria-current="activeHeading === heading.id ? 'location' : undefined"
                  :style="{ marginInlineStart: `${(heading.level - 1) * 0.5}rem` }">{{ heading.title }}</a>
              </li>
            </ol>
          </nav>
        </div>
      </div>

      <section class="workspace-page min-w-0" aria-label="Page">
        <p v-if="loadingPage" class="p-4 text-slate-600 dark:text-slate-400" role="status">Opening page…</p>
        <p v-else-if="pageError" class="p-4 text-red-800 dark:text-red-300" role="alert">{{ pageError }}</p>
        <Editor v-else-if="currentPage" :key="currentPage.id" :page="currentPage" :folders="folderRows"
          @headings="headings = $event" @active-heading="activeHeading = $event" @saved="updatePage" />
        <p v-else class="p-4 text-slate-600 dark:text-slate-400">Create a page or select one to start writing.</p>
      </section>
    </div>
  </main>
</template>

<style scoped>
@reference "./style.css";

.workspace-layout {
  display: grid;
  grid-template-areas: "navigator" "outline" "page";
  grid-template-columns: minmax(0, 1fr);
  justify-content: center;
  align-items: start;
}

.workspace-page {
  grid-area: page;
}

.navigator-pane {
  grid-area: navigator;
}

.outline-pane {
  grid-area: outline;
}

.workspace-pane {
  display: grid;
  grid-template-rows: 0fr;
  min-width: 0;
  opacity: 0;
  transition: grid-template-rows 200ms ease, opacity 160ms ease;
}

.workspace-pane.pane-open {
  grid-template-rows: 1fr;
  opacity: 1;
}

.workspace-pane > div > :first-child {
  margin-block-end: 1rem;
}

.outline-pane [aria-current="location"] {
  @apply bg-slate-200 dark:bg-slate-700 font-semibold text-slate-950 dark:text-slate-100;
}

@media (min-width: 64rem) {
  .workspace-layout {
    --pane-width: clamp(12rem, 19vw, 15rem);
    --navigator-width: 0rem;
    --outline-width: 0rem;
    grid-template-areas: "navigator page outline";
    grid-template-columns: var(--navigator-width) minmax(0, 1fr) var(--outline-width);
    transition: grid-template-columns 200ms ease;
  }

  .workspace-layout.navigator-open {
    --navigator-width: var(--pane-width);
  }

  .workspace-layout.outline-open {
    --outline-width: var(--pane-width);
  }

  .workspace-pane,
  .workspace-pane.pane-open {
    position: sticky;
    top: 5rem;
    grid-template-rows: 1fr;
    overflow: hidden;
    transition: opacity 160ms ease;
  }

  .workspace-pane > div {
    width: var(--pane-width);
  }

  .navigator-pane > div {
    padding-inline-end: 1.5rem;
  }

  .outline-pane > div {
    padding-inline-start: 1.5rem;
  }

  .workspace-pane > div > :first-child {
    margin-block-end: 0;
    max-height: calc(100vh - 6rem);
    overflow: auto;
  }
}

@media (prefers-reduced-motion: reduce) {
  .workspace-layout,
  .workspace-pane {
    transition: none;
  }
}

.workspace-item {
  @apply block w-full truncate rounded-md px-2 py-1.5 text-left hover:bg-slate-200 dark:hover:bg-slate-700;
}

.workspace-item[aria-pressed="true"],
.workspace-item[aria-current="page"] {
  @apply bg-slate-200 dark:bg-slate-700 font-medium text-slate-950 dark:text-slate-100;
}

.workspace-button {
  @apply rounded-md border border-slate-300 dark:border-slate-600 px-2 py-1.5 disabled:opacity-60;
}
</style>
