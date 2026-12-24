<script setup lang="ts">
import ThemeToggle from './ThemeToggle.vue'
import { computed, nextTick, onMounted, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Editor from './Editor.vue'
import type { HeadingLink } from './headingLinks'
import {
  createFolder, createPage, deleteFolder, deletePage, loadPage, loadWorkspace,
  setFolderArchived, setPageArchived, WorkspaceError,
  type Folder, type Page, type PageSummary,
} from './workspaceApi'

const route = useRoute()
const router = useRouter()
const folders = ref<Folder[]>([])
const pages = ref<PageSummary[]>([])
const archivedPages = ref<PageSummary[]>([])
const archiveOpen = ref(false)
const folderActions = ref<HTMLDialogElement>()
const actionFolder = ref<Folder | null>(null)
const archivedFolders = computed(() => folders.value.filter((folder) => folder.archived))
const pageActionBusy = ref(false)
const pageActionError = ref('')
const pageActionNotice = ref('')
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
const navigatorSections = [
  { kind: 'folder', heading: 'Folders', createLabel: 'New folder', fieldLabel: 'Folder name' },
  { kind: 'page', heading: 'Pages', createLabel: 'New page', fieldLabel: 'Page title' },
] as const
const name = ref('')
const busy = ref(false)
const pageId = computed(() => typeof route.params.pageId === 'string' ? route.params.pageId : '')
const visiblePages = computed(() => pages.value
  .filter((page) => page.folder_id === activeFolder.value)
  .sort((a, b) => a.title.localeCompare(b.title)))

const folderRows = computed(() => {
  const children = new Map<string | null, Folder[]>()
  for (const folder of folders.value) {
    if (folder.archived) continue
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

function applyWorkspace(workspace: Awaited<ReturnType<typeof loadWorkspace>>) {
  folders.value = workspace.folders ?? []
  pages.value = workspace.pages ?? []
  archivedPages.value = workspace.archived_pages ?? []
}

const workspaceRequest = new AbortController()
onMounted(async () => {
  try {
    const workspace = await loadWorkspace(workspaceRequest.signal)
    applyWorkspace(workspace)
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
  pageActionError.value = ''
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
    upsertPage(page)
    archiveOpen.value = page.archived
    if (!page.archived) activeFolder.value = page.folder_id
  } catch (cause) {
    if (!request.signal.aborted) {
      pageError.value = cause instanceof Error ? cause.message : 'Could not open the page.'
    }
  } finally {
    if (!request.signal.aborted) loadingPage.value = false
  }
}, { immediate: true })

async function openCreate(kind: 'folder' | 'page') {
  if (creating.value !== kind) {
    creating.value = kind
    name.value = ''
    createError.value = ''
  }
  await nextTick()
  document.getElementById(`workspace-${kind}-name`)?.focus()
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

function upsertPage({ id, title, folder_id, archived }: Page) {
  const list = archived ? archivedPages : pages
  const otherList = archived ? pages : archivedPages
  otherList.value = otherList.value.filter((page) => page.id !== id)
  const index = list.value.findIndex((page) => page.id === id)
  if (index < 0) {
    list.value.push({ id, title, folder_id })
  } else {
    list.value[index] = { id, title, folder_id }
  }
}

function updatePage(page: Page) {
  upsertPage(page)
  currentPage.value = page
  activeFolder.value = page.folder_id
}

function openFolderActions(folder: Folder) {
  actionFolder.value = folder
  folderActions.value?.showModal()
}

function insideFolder(folderId: string | null, ancestorId: string) {
  while (folderId) {
    if (folderId === ancestorId) return true
    folderId = folders.value.find((folder) => folder.id === folderId)?.parent_id ?? null
  }
  return false
}

async function changeFolder(action: 'archive' | 'restore' | 'delete') {
  const folder = actionFolder.value
  if (!folder || busy.value || pageActionBusy.value) return
  folderActions.value?.close()
  if (action === 'delete' && !window.confirm(
    `Permanently delete “${folder.name}” and all its subfolders and pages? This cannot be undone.`,
  )) return

  busy.value = true
  pageActionError.value = ''
  pageActionNotice.value = ''
  try {
    const openPage = currentPage.value ?? pages.value.find(({ id }) => id === pageId.value) ??
      archivedPages.value.find(({ id }) => id === pageId.value)
    if (action !== 'restore' && openPage && insideFolder(openPage.folder_id, folder.id)) {
      const failure = await router.replace({ name: 'workspace', params: { pageId: '' } })
      if (failure || pageId.value) return
    }

    const resetSelection = insideFolder(activeFolder.value, folder.id)
    if (action === 'delete') {
      await deleteFolder(folder.id)
      pageActionNotice.value = 'Folder and its contents permanently deleted.'
    } else {
      await setFolderArchived(folder.id, { archived: action === 'archive' })
      pageActionNotice.value = action === 'archive' ? 'Folder and its contents moved to Archive.' : 'Folder restored.'
    }
    if (resetSelection) activeFolder.value = folder.parent_id
    if (action === 'restore') {
      activeFolder.value = folder.id
      archiveOpen.value = false
    }
    applyWorkspace(await loadWorkspace(workspaceRequest.signal))
  } catch (cause) {
    pageActionError.value = cause instanceof Error ? cause.message : 'Could not change the folder.'
  } finally {
    busy.value = false
  }
}

async function changePage(action: 'archive' | 'restore' | 'delete') {
  const page = currentPage.value
  if (!page || pageActionBusy.value || busy.value) return
  if (action === 'delete' && !window.confirm(`Permanently delete “${page.title}”? This cannot be undone.`)) return

  pageActionBusy.value = true
  pageActionError.value = ''
  pageActionNotice.value = ''
  try {
    if (action === 'delete') {
      await deletePage(page.id, page.revision)
      pages.value = pages.value.filter(({ id }) => id !== page.id)
      archivedPages.value = archivedPages.value.filter(({ id }) => id !== page.id)
      pageActionNotice.value = 'Page permanently deleted.'
    } else {
      const changed = await setPageArchived(page.id, { archived: action === 'archive', revision: page.revision })
      upsertPage(changed)
      pageActionNotice.value = action === 'archive' ? 'Page moved to Archive.' : 'Page restored.'
      if (action === 'restore' && pageId.value === page.id) {
        currentPage.value = changed
        activeFolder.value = changed.folder_id
        archiveOpen.value = false
      }
    }
    if (action !== 'restore' && pageId.value === page.id) {
      await router.replace({ name: 'workspace', params: { pageId: '' } })
    }
  } catch (cause) {
    if (pageId.value === page.id) {
      pageActionError.value = cause instanceof Error ? cause.message : 'Could not change the page.'
    }
  } finally {
    pageActionBusy.value = false
  }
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
            <template v-if="archiveOpen">
              <nav aria-label="Archived folders">
                <h2 class="text-sm font-semibold">Archived folders</h2>
                <p v-if="archivedFolders.length === 0" class="mt-2 text-sm text-slate-600 dark:text-slate-400">No archived folders.</p>
                <ul v-else class="mt-2 max-h-64 overflow-auto text-sm">
                  <li v-for="folder in archivedFolders" :key="folder.id">
                    <button type="button" class="workspace-item" :disabled="busy || pageActionBusy"
                      @click="openFolderActions(folder)">{{ folder.name }}</button>
                  </li>
                </ul>
              </nav>
              <nav aria-label="Archived pages">
                <h2 class="text-sm font-semibold">Archived pages</h2>
                <p v-if="archivedPages.length === 0" class="text-sm text-slate-600 dark:text-slate-400">No archived pages.</p>
                <ul v-else class="max-h-64 overflow-auto text-sm">
                  <li v-for="page in [...archivedPages].sort((a, b) => a.title.localeCompare(b.title))" :key="page.id">
                    <RouterLink :to="{ name: 'workspace', params: { pageId: page.id } }" class="workspace-item">
                      {{ page.title }}
                    </RouterLink>
                  </li>
                </ul>
              </nav>
            </template>
            <template v-else>
              <section v-for="section in navigatorSections" :key="section.kind"
                :aria-labelledby="`workspace-${section.kind}-heading`">
                <div class="flex items-center gap-1">
                  <h2 :id="`workspace-${section.kind}-heading`" class="text-sm font-semibold">{{ section.heading }}</h2>
                  <button type="button" :aria-label="section.createLabel" :title="section.createLabel"
                    :aria-expanded="creating === section.kind"
                    class="inline-flex size-7 items-center justify-center rounded-md text-slate-600 enabled:hover:bg-slate-200 disabled:opacity-60 dark:text-slate-300 dark:enabled:hover:bg-slate-700"
                    :disabled="busy" @click="openCreate(section.kind)">
                    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
                      stroke-linecap="round" class="size-4">
                      <path d="M12 5v14M5 12h14" />
                    </svg>
                  </button>
                </div>
                <form v-if="creating === section.kind" class="mt-2 space-y-2 text-sm" @submit.prevent="create">
                  <label :for="`workspace-${section.kind}-name`" class="block font-medium">{{ section.fieldLabel }}</label>
                  <input :id="`workspace-${section.kind}-name`" v-model="name" required maxlength="120" :disabled="busy"
                    class="w-full rounded-md border border-slate-300 dark:border-slate-600 bg-white dark:bg-slate-950 px-2 py-1.5">
                  <p v-if="createError" class="text-red-800 dark:text-red-300" role="alert">{{ createError }}</p>
                  <div class="flex gap-2">
                    <button type="submit" class="workspace-button bg-slate-900 dark:bg-slate-200 text-white dark:text-slate-950"
                      :disabled="busy || !name.trim()">Create</button>
                    <button type="button" class="px-2" :disabled="busy" @click="creating = null">Cancel</button>
                  </div>
                </form>
                <template v-if="section.kind === 'folder'">
                  <ul v-if="folderRows.length" class="mt-2 max-h-64 overflow-auto text-sm">
                    <li v-for="{ folder, depth, path } in folderRows" :key="folder.id"
                      class="flex items-stretch rounded-md hover:bg-slate-200 dark:hover:bg-slate-700"
                      :class="{ 'bg-slate-200 font-medium text-slate-950 dark:bg-slate-700 dark:text-slate-100': activeFolder === folder.id }">
                      <button type="button" class="min-w-0 flex-1 truncate rounded-md py-1.5 pr-1 text-left"
                        :aria-pressed="activeFolder === folder.id"
                        :style="{ paddingInlineStart: `${0.5 + Math.min(depth, 5) * 0.6}rem` }"
                        :title="path" :disabled="busy"
                        @click="activeFolder = activeFolder === folder.id ? null : folder.id">{{ folder.name }}</button>
                      <button type="button" aria-haspopup="dialog" :aria-label="`Actions for ${path}`" title="Folder actions"
                        class="inline-flex shrink-0 items-center justify-center rounded-md px-2 hover:bg-slate-300 dark:hover:bg-slate-600"
                        :disabled="busy || pageActionBusy" @click="openFolderActions(folder)">
                        <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" class="size-4">
                          <circle cx="5" cy="12" r="1.75" />
                          <circle cx="12" cy="12" r="1.75" />
                          <circle cx="19" cy="12" r="1.75" />
                        </svg>
                      </button>
                    </li>
                  </ul>
                </template>
                <template v-else>
                  <p v-if="visiblePages.length === 0" class="mt-2 text-sm text-slate-600 dark:text-slate-400">No pages here yet.</p>
                  <ul v-else class="mt-2 max-h-64 overflow-auto text-sm">
                    <li v-for="page in visiblePages" :key="page.id">
                      <RouterLink :to="{ name: 'workspace', params: { pageId: page.id } }" class="workspace-item">
                        {{ page.title }}
                      </RouterLink>
                    </li>
                  </ul>
                </template>
              </section>
            </template>
            <div class="border-t border-slate-200 pt-3 dark:border-slate-800">
              <button type="button" class="workspace-item text-sm"
                :disabled="busy" @click="archiveOpen = !archiveOpen; creating = null">
                {{ archiveOpen ? 'Back to workspace' : 'Archive' }}
              </button>
            </div>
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
        <p v-if="pageActionNotice" class="mb-3 text-sm text-slate-600 dark:text-slate-400" role="status">{{ pageActionNotice }}</p>
        <p v-if="pageActionError" class="mb-3 text-sm text-red-800 dark:text-red-300" role="alert">{{ pageActionError }}</p>
        <p v-if="loadingPage" class="p-4 text-slate-600 dark:text-slate-400" role="status">Opening page…</p>
        <p v-else-if="pageError" class="p-4 text-red-800 dark:text-red-300" role="alert">{{ pageError }}</p>
        <Editor v-else-if="currentPage" :key="`${currentPage.id}:${currentPage.archived}`" :page="currentPage"
          :folders="folderRows" :pages="pages" :page-action-busy="pageActionBusy || busy"
          @headings="headings = $event" @active-heading="activeHeading = $event"
          @saved="updatePage" @page-action="changePage" />
        <p v-else class="p-4 text-slate-600 dark:text-slate-400">Create a page or select one to start writing.</p>
      </section>
    </div>
    <dialog ref="folderActions" aria-labelledby="folder-actions-title" @click.self="folderActions?.close()"
      class="m-auto w-[calc(100%_-_2rem)] max-w-sm rounded-2xl border border-slate-200 bg-white text-slate-900 shadow-2xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
      <div class="flex items-start justify-between gap-4 border-b border-slate-200 px-5 py-4 dark:border-slate-800">
        <div class="min-w-0">
          <h2 id="folder-actions-title" class="text-lg font-semibold">Folder actions</h2>
          <p class="truncate text-sm text-slate-600 dark:text-slate-400">{{ actionFolder?.name }}</p>
        </div>
        <form method="dialog">
          <button type="submit" class="workspace-button text-sm" autofocus>Close</button>
        </form>
      </div>
      <div class="grid gap-1 p-2.5 text-sm">
        <button type="button" class="workspace-item" @click="changeFolder(actionFolder?.archived ? 'restore' : 'archive')">
          {{ actionFolder?.archived ? 'Restore folder' : 'Archive folder' }}
        </button>
        <div class="mt-1 border-t border-slate-200 pt-2 dark:border-slate-800">
          <button type="button" class="workspace-item text-red-800 dark:text-red-300" @click="changeFolder('delete')">
            Delete folder
          </button>
        </div>
      </div>
    </dialog>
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
