<script setup lang="ts">
import ThemeToggle from './ThemeToggle.vue'
import { desktopWebsitePlatform } from './desktopDownloads'
import { computed, nextTick, onMounted, onScopeDispose, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Editor from './Editor.vue'
import ShareDialog from './ShareDialog.vue'
import PageActionIcon from './PageActionIcon.vue'
import type { HeadingLink } from './headingLinks'
import {
  createFolder, createPage, deleteFolder, deletePage, loadPage, loadWorkspace, reorderWorkspace,
  renameFolder, renamePage, setFolderArchived, setPageArchived, WorkspaceError,
  type Folder, type Page, type PageSummary, type SharedItem, type ShareKind,
} from './workspaceApi'

const showDesktopDownload = Boolean(desktopWebsitePlatform())
const route = useRoute()
const router = useRouter()
const folders = ref<Folder[]>([])
const pages = ref<PageSummary[]>([])
const archivedPages = ref<PageSummary[]>([])
const archiveOpen = ref(false)
const sharedItems = ref<SharedItem[]>([])
const expandedSharedFolders = ref(new Set<string>())
const selectedSharedFolder = ref<string | null>(null)
const sharing = ref<{ kind: ShareKind; id: string; label: string }>()
const sharedRows = computed(() => {
  const children = new Map<string | null, SharedItem[]>()
  for (const item of sharedItems.value) {
    const siblings = children.get(item.parent_id) ?? []
    siblings.push(item)
    children.set(item.parent_id, siblings)
  }
  const rows: { item: SharedItem; depth: number }[] = []
  function visit(parent: string | null, depth: number) {
    for (const item of children.get(parent) ?? []) {
      rows.push({ item, depth })
      if (item.is_folder && expandedSharedFolders.value.has(item.id)) visit(item.id, depth + 1)
    }
  }
  visit(null, 0)
  return rows
})

function revealSharedFolder(id: string | null) {
  while (id) {
    expandedSharedFolders.value.add(id)
    id = sharedItems.value.find(item => item.id === id)?.parent_id ?? null
  }
}

async function openSharedFolder(id: string) {
  if (selectedSharedFolder.value === id && expandedSharedFolders.value.has(id)) {
    expandedSharedFolders.value.delete(id)
    selectedSharedFolder.value = null
    return
  }
  await router.push({ name: 'workspace', query: { folder: id } })
  if (route.query.folder === id) {
    selectedSharedFolder.value = id
    revealSharedFolder(id)
  }
}

watch([() => route.query.folder, sharedItems, folders], ([id]) => {
  if (typeof id !== 'string') {
    selectedSharedFolder.value = null
    return
  }
  if (sharedItems.value.some(item => item.id === id && item.is_folder)) {
    selectedSharedFolder.value = id
    revealSharedFolder(id)
    archiveOpen.value = false
  } else if (folders.value.some(item => item.id === id && !item.archived)) {
    selectFolder(id)
    archiveOpen.value = false
  }
})
type ItemAction = 'archive' | 'restore' | 'delete'
type ContextTarget =
  | { kind: 'root' }
  | { kind: 'folder'; folder: Folder }
  | { kind: 'page'; id: string; archived: boolean; label: string }

const renameDialog = ref<HTMLDialogElement>()
const renameInput = ref<HTMLInputElement>()
const renameTarget = ref<Exclude<ContextTarget, { kind: 'root' }>>()
const renameName = ref('')
const renameError = ref('')
const contextMenu = ref<HTMLElement>()
const contextTarget = ref<ContextTarget>()
let contextTrigger: HTMLElement | undefined
const deleteDialog = ref<HTMLDialogElement>()
const deleteTarget = ref<{ kind: 'folder'; folder: Folder } | { kind: 'page'; page: Page } | null>(null)
const archivedFolders = computed(() => folders.value.filter((folder) => folder.archived))
const pageActionBusy = ref(false)
const pageActionError = ref('')
const pageActionNotice = ref('')
const sidebarOpenStorageKey = 'serpentmaster.workspace.sidebarOpen'

function loadSidebarOpen() {
  try {
    const saved = JSON.parse(localStorage.getItem(sidebarOpenStorageKey) ?? 'null')
    return {
      navigator: typeof saved?.navigator === 'boolean' ? saved.navigator : true,
      outline: typeof saved?.outline === 'boolean' ? saved.outline : false,
    }
  } catch {
    return { navigator: true, outline: false }
  }
}

const savedSidebarOpen = loadSidebarOpen()
const navigatorOpen = ref(savedSidebarOpen.navigator)
const outlineOpen = ref(savedSidebarOpen.outline)

watch([navigatorOpen, outlineOpen], ([navigator, outline]) => {
  try {
    localStorage.setItem(sidebarOpenStorageKey, JSON.stringify({ navigator, outline }))
  } catch {
    // Toggling still works when browser storage is unavailable.
  }
})

type Sidebar = 'navigator' | 'outline'

const minSidebarWidth = 192
const maxSidebarWidth = 336
const sidebarWidthStorageKey = 'serpentmaster.workspace.sidebarWidths'

function readSidebarWidth(width: unknown) {
  return typeof width === 'number' && Number.isFinite(width)
    ? Math.min(maxSidebarWidth, Math.max(minSidebarWidth, width))
    : 240
}

function loadSidebarWidths(): Record<Sidebar, number> {
  try {
    const saved = JSON.parse(localStorage.getItem(sidebarWidthStorageKey) ?? 'null')
    return { navigator: readSidebarWidth(saved?.navigator), outline: readSidebarWidth(saved?.outline) }
  } catch {
    return { navigator: 240, outline: 240 }
  }
}

const sidebarWidths = ref(loadSidebarWidths())

function saveSidebarWidths() {
  try {
    localStorage.setItem(sidebarWidthStorageKey, JSON.stringify(sidebarWidths.value))
  } catch {
    // Resizing still works when browser storage is unavailable.
  }
}
const sidebarDrag = ref<{ sidebar: Sidebar; pointerId: number; startX: number; startWidth: number } | null>(null)

function setSidebarWidth(sidebar: Sidebar, width: number) {
  sidebarWidths.value[sidebar] = Math.min(maxSidebarWidth, Math.max(minSidebarWidth, width))
}

function startSidebarResize(sidebar: Sidebar, event: PointerEvent) {
  if (event.button !== 0 || sidebarDrag.value) return
  const handle = event.currentTarget as HTMLElement
  handle.focus({ preventScroll: true })
  handle.setPointerCapture(event.pointerId)
  sidebarDrag.value = {
    sidebar, pointerId: event.pointerId, startX: event.clientX, startWidth: sidebarWidths.value[sidebar],
  }
}

function moveSidebarResize(event: PointerEvent) {
  const drag = sidebarDrag.value
  if (drag?.pointerId !== event.pointerId) return
  const direction = drag.sidebar === 'navigator' ? 1 : -1
  setSidebarWidth(drag.sidebar, drag.startWidth + direction * (event.clientX - drag.startX))
}

function endSidebarResize(event: PointerEvent) {
  if (sidebarDrag.value?.pointerId !== event.pointerId) return
  sidebarDrag.value = null
  saveSidebarWidths()
}

function resizeSidebarWithKey(sidebar: Sidebar, event: KeyboardEvent) {
  const direction = sidebar === 'navigator' ? 1 : -1
  switch (event.key) {
    case 'ArrowLeft':
      setSidebarWidth(sidebar, sidebarWidths.value[sidebar] - direction * 16)
      break
    case 'ArrowRight':
      setSidebarWidth(sidebar, sidebarWidths.value[sidebar] + direction * 16)
      break
    case 'Home':
      setSidebarWidth(sidebar, minSidebarWidth)
      break
    case 'End':
      setSidebarWidth(sidebar, maxSidebarWidth)
      break
    default:
      return
  }
  event.preventDefault()
  saveSidebarWidths()
}

const headings = ref<HeadingLink[]>([])
const activeHeading = ref<string | null>(null)
const outlineContents = ref<HTMLElement>()
const activeFolder = ref<string | null>(null)
const currentPage = ref<Page | null>(null)
const pageEditor = ref<InstanceType<typeof Editor>>()
const initiallyEditing = ref(false)
let newlyCreatedPageId: string | undefined
const loading = ref(true)
const loadingPage = ref(false)
const signedOut = ref(false)
const workspaceError = ref('')
const pageError = ref('')
const createError = ref('')
const creating = ref<'folder' | 'page' | null>(null)
const createMenuOpen = ref(false)
const createButton = ref<HTMLButtonElement>()
const expandedFolders = ref(new Set<string>())
const name = ref('')
const busy = ref(false)
const pageId = computed(() => typeof route.params.pageId === 'string' ? route.params.pageId : '')
type NavigationItem = DraggedItem & { label: string; sortOrder: number | null } & (
  { kind: 'folder'; folder: Folder } | { kind: 'page' }
)

const childrenByParent = computed(() => {
  const children = new Map<string | null, NavigationItem[]>()
  function add(item: NavigationItem) {
    const siblings = children.get(item.parent) ?? []
    siblings.push(item)
    children.set(item.parent, siblings)
  }
  for (const folder of folders.value) {
    if (folder.archived) continue
    add({
      kind: 'folder', folder, id: folder.id, parent: folder.parent_id, label: folder.name, sortOrder: folder.sort_order,
    })
  }
  for (const page of pages.value) {
    add({ kind: 'page', id: page.id, parent: page.folder_id, label: page.title, sortOrder: page.sort_order })
  }
  for (const siblings of children.values()) {
    siblings.sort((a, b) =>
      (a.sortOrder ?? Number.MAX_SAFE_INTEGER) - (b.sortOrder ?? Number.MAX_SAFE_INTEGER) ||
      a.label.localeCompare(b.label) || a.id.localeCompare(b.id))
  }
  return children
})

const folderRows = computed(() => {
  const rows: { folder: Folder; path: string }[] = []
  function visit(parent: string | null, prefix: string) {
    for (const item of childrenByParent.value.get(parent) ?? []) {
      if (item.kind !== 'folder') continue
      const path = prefix ? `${prefix} / ${item.label}` : item.label
      rows.push({ folder: item.folder, path })
      visit(item.id, path)
    }
  }
  visit(null, '')
  return rows
})

const searchDialog = ref<HTMLDialogElement>()
const searchInput = ref<HTMLInputElement>()
const searchQuery = ref('')
const searchIndex = ref(0)
const searchAvailable = computed(() => !loading.value && !signedOut.value && !workspaceError.value)
const searchItems = computed(() => {
  const paths = new Map(folderRows.value.map(({ folder, path }) => [folder.id, path]))
  function location(parent: string | null, archived: boolean) {
    if (archived) return 'Archive'
    return (parent && paths.get(parent)) || 'Workspace'
  }
  function pageItem(page: PageSummary, archived: boolean) {
    return { id: page.id, kind: 'page' as const, label: page.title, archived, path: location(page.folder_id, archived) }
  }
  return [
    ...folders.value.map(folder => ({
      id: folder.id, kind: 'folder' as const, label: folder.name, archived: folder.archived,
      path: location(folder.parent_id, folder.archived),
    })),
    ...pages.value.map(page => pageItem(page, false)),
    ...archivedPages.value.map(page => pageItem(page, true)),
  ].map(item => ({ ...item, normalized: item.label.toLowerCase() }))
})
const searchResults = computed(() => {
  const query = searchQuery.value.trim().toLowerCase()
  if (!query) return []
  return searchItems.value.filter(item => item.normalized.includes(query)).sort((a, b) =>
    Number(b.normalized.startsWith(query)) - Number(a.normalized.startsWith(query)) ||
    a.label.localeCompare(b.label) || a.path.localeCompare(b.path))
})
const selectedSearchResult = computed(() => searchResults.value[searchIndex.value])
function searchResultId(item: (typeof searchItems.value)[number]) {
  return `workspace-search-${item.kind}-${item.id}`
}

watch(searchQuery, () => { searchIndex.value = 0 })
watch(selectedSearchResult, (item) => {
  if (item && searchDialog.value?.open) {
    document.getElementById(searchResultId(item))?.scrollIntoView({ block: 'nearest' })
  }
}, { flush: 'post' })

function openSearch() {
  const dialog = searchDialog.value
  if (!searchAvailable.value || !dialog || dialog.open) return
  searchQuery.value = ''
  searchIndex.value = 0
  dialog.showModal()
  searchInput.value?.focus()
}

function searchShortcut(event: KeyboardEvent) {
  if (event.isComposing || event.altKey || event.shiftKey || !(event.metaKey || event.ctrlKey) ||
    event.key.toLowerCase() !== 'k' || !searchAvailable.value ||
    document.querySelector('dialog[open]:not(#workspace-search)')) return
  event.preventDefault()
  event.stopPropagation()
  openSearch()
}

function moveSearchSelection(delta: number) {
  const length = searchResults.value.length
  if (length) searchIndex.value = (searchIndex.value + delta + length) % length
}

async function openSearchResult(item = selectedSearchResult.value) {
  if (!item) return
  searchDialog.value?.close()
  if (item.kind === 'page') {
    await router.push({ name: 'workspace', params: { pageId: item.id } })
    return
  }
  navigatorOpen.value = true
  archiveOpen.value = item.archived
  if (item.archived) {
    const folder = folders.value.find(folder => folder.id === item.id)
    await nextTick()
    const trigger = document.getElementById(`workspace-archived-folder-${item.id}`)
    if (folder && trigger) void showContextMenu({ kind: 'folder', folder }, trigger)
  } else {
    createMenuOpen.value = false
    selectFolder(item.id)
    await nextTick()
    document.getElementById(`workspace-folder-${item.id}`)?.scrollIntoView({ block: 'nearest' })
  }
}

const navigationRows = computed(() => {
  const rows: (NavigationItem & { depth: number })[] = []
  function visit(parent: string | null, depth: number) {
    for (const item of childrenByParent.value.get(parent) ?? []) {
      rows.push({ ...item, depth })
      if (item.kind === 'folder' && expandedFolders.value.has(item.id)) visit(item.id, depth + 1)
    }
  }
  visit(null, 0)
  return rows
})

const createDestination = computed(() => folders.value.find(folder => folder.id === activeFolder.value)?.name ?? 'Workspace')

const defaultTabTitle = document.title
watch(() => currentPage.value?.title ?? createDestination.value, (title) => {
  document.title = `${title} · ${defaultTabTitle}`
}, { immediate: true })
onScopeDispose(() => {
  document.title = defaultTabTitle
})

function revealFolder(id: string | null) {
  while (id) {
    expandedFolders.value.add(id)
    id = folders.value.find(folder => folder.id === id)?.parent_id ?? null
  }
}

function selectFolder(id: string | null) {
  activeFolder.value = id
  revealFolder(id)
}

function toggleFolder(id: string) {
  activeFolder.value = id
  if (expandedFolders.value.has(id)) expandedFolders.value.delete(id)
  else expandedFolders.value.add(id)
}

function applyWorkspace(workspace: Awaited<ReturnType<typeof loadWorkspace>>) {
  folders.value = workspace.folders ?? []
  pages.value = workspace.pages ?? []
  archivedPages.value = workspace.archived_pages ?? []
  sharedItems.value = workspace.shared_items ?? []
}

type DraggedItem = {
  kind: 'folder' | 'page'
  id: string
  parent: string | null
}

type DropTarget = {
  kind: 'folder' | 'page'
  id: string | null
  parent: string | null
}

const dragged = ref<DraggedItem>()
const dropIndicator = ref<{ id: string | null; position: 'before' | 'after' | 'inside' }>()
const reordering = ref(false)
const reorderError = ref('')
const folderHoverDelay = 1000
let pendingExpansion: { id: string; timer: number } | undefined

function cancelFolderExpansion() {
  if (!pendingExpansion) return
  window.clearTimeout(pendingExpansion.timer)
  pendingExpansion = undefined
}

function scheduleFolderExpansion(id: string | null) {
  if (pendingExpansion?.id === id) return
  cancelFolderExpansion()
  if (id === null || expandedFolders.value.has(id)) return

  pendingExpansion = {
    id,
    timer: window.setTimeout(() => {
      pendingExpansion = undefined
      if (dragged.value && canReorder()) expandedFolders.value.add(id)
    }, folderHoverDelay),
  }
}

function canReorder() {
  return !busy.value && !pageActionBusy.value && !loadingPage.value && !reordering.value
}

function clearDrag() {
  cancelFolderExpansion()
  dragged.value = undefined
  dropIndicator.value = undefined
}

function startDrag(event: DragEvent, item: DraggedItem, label: string) {
  if (!canReorder() || !event.dataTransfer) {
    event.preventDefault()
    return
  }
  dragged.value = item
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', item.id)

  const bounds = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const preview = document.createElement('div')
  preview.className = 'workspace-drag-preview pointer-events-none fixed z-50 content-center truncate rounded-md ' +
    'border border-sky-500 bg-white px-2 text-sm font-medium text-slate-950 dark:bg-slate-800 dark:text-slate-100'
  preview.textContent = label
  preview.setAttribute('aria-hidden', 'true')
  preview.style.left = `${bounds.left}px`
  preview.style.top = `${bounds.top}px`
  preview.style.width = `${bounds.width}px`
  preview.style.height = `${bounds.height}px`
  document.body.append(preview)
  // Keep the preview in the viewport until the browser captures the drag image.
  event.dataTransfer.setDragImage(preview, event.clientX - bounds.left, event.clientY - bounds.top)
  requestAnimationFrame(() => preview.remove())
}

function getDropPosition(event: DragEvent, target: DropTarget) {
  const item = dragged.value
  if (!item || !canReorder() || item.id === target.id) return
  if (!target.id) return item.parent !== null ? 'inside' : undefined

  const bounds = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const offset = (event.clientY - bounds.top) / bounds.height
  const center = offset >= 0.25 && offset <= 0.75
  const inside = target.kind === 'folder' && center
  const destination = inside ? target.id : target.parent
  if (item.kind === 'folder' && insideFolder(destination, item.id)) return
  if (inside) return item.parent !== destination ? 'inside' : undefined
  return offset < 0.5 ? 'before' : 'after'
}

function dragOver(event: DragEvent, target: DropTarget) {
  const position = getDropPosition(event, target)
  scheduleFolderExpansion(position === 'inside' ? target.id : null)
  if (!position) {
    dropIndicator.value = undefined
    return
  }
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  dropIndicator.value = { id: target.id, position }
}

function dragLeave(event: DragEvent, id: string | null) {
  if (event.relatedTarget instanceof Node && (event.currentTarget as HTMLElement).contains(event.relatedTarget)) return
  if (pendingExpansion?.id === id) cancelFolderExpansion()
  if (dropIndicator.value?.id === id) dropIndicator.value = undefined
}

function dropClass(id: string | null) {
  return dropIndicator.value?.id === id ? `drop-${dropIndicator.value.position}` : undefined
}

async function dropItem(event: DragEvent, target: DropTarget) {
  const item = dragged.value
  const position = getDropPosition(event, target)
  clearDrag()
  if (!item || !position) return
  event.preventDefault()

  const destination = position === 'inside' ? target.id : target.parent
  const before = (childrenByParent.value.get(destination) ?? []).map(({ id }) => id)
  const ids = before.filter(id => id !== item.id)
  const index = position === 'inside' ? ids.length : ids.findIndex(id => id === target.id)
  if (index < 0) return
  ids.splice(index + Number(position === 'after'), 0, item.id)
  if (ids.length === before.length && ids.every((id, index) => id === before[index])) return

  reordering.value = true
  reorderError.value = ''
  try {
    const { revision } = await reorderWorkspace({
      kind: item.kind, item_id: item.id, source_id: item.parent, destination_id: destination, item_ids: ids,
    })
    const positions = new Map(ids.map((id, index) => [id, index + 1]))
    folders.value = folders.value.map(folder => {
      const sortOrder = positions.get(folder.id)
      if (sortOrder === undefined) return folder
      return { ...folder, parent_id: destination, sort_order: sortOrder }
    })
    pages.value = pages.value.map(page => {
      const sortOrder = positions.get(page.id)
      if (sortOrder === undefined) return page
      return { ...page, folder_id: destination, sort_order: sortOrder }
    })
    const open = currentPage.value
    if (item.kind === 'page' && open?.id === item.id && item.parent !== destination && open.revision + 1 === revision) {
      currentPage.value = { ...open, folder_id: destination, revision, sort_order: positions.get(item.id) ?? null }
    }
    revealFolder(destination)
  } catch (cause) {
    reorderError.value = cause instanceof Error ? cause.message : 'Could not reorder the workspace.'
    if (cause instanceof WorkspaceError && cause.status === 409) {
      try {
        applyWorkspace(await loadWorkspace(workspaceRequest.signal))
      } catch {
        reorderError.value = 'Could not refresh the workspace. Reload and try again.'
      }
    }
  } finally {
    reordering.value = false
  }
}

const workspaceRequest = new AbortController()
onMounted(async () => {
  window.addEventListener('keydown', searchShortcut, true)
  window.addEventListener('resize', dismissContextMenu)
  window.addEventListener('pointerdown', dismissContextMenu, true)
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
onScopeDispose(() => {
  window.removeEventListener('keydown', searchShortcut, true)
  window.removeEventListener('resize', dismissContextMenu)
  window.removeEventListener('pointerdown', dismissContextMenu, true)
  cancelFolderExpansion()
  workspaceRequest.abort()
})

watch([pageId, archiveOpen, navigatorOpen], () => dismissContextMenu())

watch(pageId, () => {
  pageActionError.value = ''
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

  initiallyEditing.value = id === newlyCreatedPageId
  newlyCreatedPageId = undefined
  const request = new AbortController()
  onCleanup(() => request.abort())
  currentPage.value = null
  loadingPage.value = true
  pageError.value = ''
  try {
    const page = await loadPage(id, request.signal)
    if (request.signal.aborted) return
    currentPage.value = page
    archiveOpen.value = page.archived
    if (page.access === 'owner') {
      upsertPage(page)
      if (!page.archived) selectFolder(page.folder_id)
    } else {
      const item = sharedItems.value.find(item => item.id === page.id && !item.is_folder)
      revealSharedFolder(item?.parent_id ?? null)
    }
  } catch (cause) {
    if (!request.signal.aborted) {
      pageError.value = cause instanceof Error ? cause.message : 'Could not open the page.'
    }
  } finally {
    if (!request.signal.aborted) loadingPage.value = false
  }
}, { immediate: true })

async function openCreate(kind: 'folder' | 'page') {
  createMenuOpen.value = false
  if (creating.value !== kind) {
    creating.value = kind
    name.value = ''
    createError.value = ''
  }
  await nextTick()
  document.getElementById(`workspace-${kind}-name`)?.focus()
}

async function create() {
  if (!creating.value || busy.value || reordering.value || !name.value.trim()) return

  const parent = activeFolder.value ?? undefined
  busy.value = true
  createError.value = ''
  try {
    if (creating.value === 'folder') {
      const folder = await createFolder({ name: name.value, parent_id: parent })
      folders.value.push(folder)
      selectFolder(folder.id)
    } else {
      const page = await createPage({ title: name.value, folder_id: parent })
      upsertPage(page)
      newlyCreatedPageId = page.id
      try {
        await router.push({ name: 'workspace', params: { pageId: page.id } })
      } finally {
        if (pageId.value !== page.id) newlyCreatedPageId = undefined
      }
    }
    creating.value = null
  } catch (cause) {
    createError.value = cause instanceof Error ? cause.message : 'Could not create the item.'
  } finally {
    busy.value = false
  }
}

function upsertPage({ id, title, folder_id, archived, sort_order }: Page) {
  const list = archived ? archivedPages : pages
  const otherList = archived ? pages : archivedPages
  otherList.value = otherList.value.filter((page) => page.id !== id)
  const index = list.value.findIndex((page) => page.id === id)
  if (index < 0) {
    list.value.push({ id, title, folder_id, sort_order })
  } else {
    const existing = list.value[index]
    list.value[index] = {
      id, title, folder_id, sort_order: existing?.folder_id === folder_id ? existing.sort_order : sort_order,
    }
  }
}

function updatePage(page: Page) {
  currentPage.value = page
  if (page.access === 'owner') {
    upsertPage(page)
    selectFolder(page.folder_id)
  } else {
    const item = sharedItems.value.find(item => item.id === page.id && !item.is_folder)
    if (item) item.label = page.title
  }
}

function shareContextItem() {
  const target = contextTarget.value
  if (target?.kind === 'page') sharing.value = { kind: 'page', id: target.id, label: target.label }
  if (target?.kind === 'folder') sharing.value = { kind: 'folder', id: target.folder.id, label: target.folder.name }
  dismissContextMenu()
}

const contextArchived = computed(() => {
  const target = contextTarget.value
  if (target?.kind === 'page') return target.archived
  return target?.kind === 'folder' && target.folder.archived
})
const contextLabel = computed(() => {
  const target = contextTarget.value
  if (target?.kind === 'folder') return target.folder.name
  return target?.kind === 'page' ? target.label : 'Workspace'
})

function closeContextMenu(restoreFocus = false) {
  contextMenu.value?.hidePopover()
  contextTarget.value = undefined
  if (restoreFocus) contextTrigger?.focus({ preventScroll: true })
  contextTrigger = undefined
}

function dismissContextMenu(event?: Event) {
  if (event?.target instanceof Node && contextMenu.value?.contains(event.target)) return
  closeContextMenu()
}

async function showContextMenu(target: ContextTarget, trigger: HTMLElement, point?: MouseEvent) {
  if (busy.value || pageActionBusy.value || reordering.value) return
  contextTarget.value = target
  contextTrigger = trigger
  createMenuOpen.value = false
  await nextTick()
  const menu = contextMenu.value
  if (!menu || contextTrigger !== trigger || !contextTarget.value) return
  const anchor = trigger.getBoundingClientRect()
  const left = point?.clientX ?? anchor.left
  const top = point?.clientY ?? anchor.bottom
  menu.style.left = left + 'px'
  menu.style.top = top + 'px'
  menu.showPopover()
  const { width, height } = menu.getBoundingClientRect()
  menu.style.left = Math.max(8, Math.min(left, document.documentElement.clientWidth - width - 8)) + 'px'
  menu.style.top = Math.max(8, Math.min(top, document.documentElement.clientHeight - height - 8)) + 'px'
  menu.querySelector('button')?.focus({ preventScroll: true })
}

function openContextMenu(event: MouseEvent | KeyboardEvent, target: ContextTarget) {
  if (event instanceof KeyboardEvent && event.key !== 'ContextMenu' && !(event.shiftKey && event.key === 'F10')) return
  event.preventDefault()
  event.stopPropagation()
  const row = event.currentTarget as HTMLElement
  const trigger = event.target instanceof HTMLElement && event.target.closest<HTMLElement>('button, a')
  void showContextMenu(target, trigger || row.querySelector('button, a') || row,
    event instanceof MouseEvent && (event.clientX || event.clientY) ? event : undefined)
}

function contextMenuKey(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    closeContextMenu(true)
    return
  }
  if (event.key === 'Tab') {
    closeContextMenu(true)
    return
  }
  if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
  const items = Array.from(contextMenu.value?.querySelectorAll('button') ?? [])
  if (!items.length) return
  event.preventDefault()
  const index = items.findIndex(item => item === document.activeElement)
  if (event.key === 'Home') items[0]?.focus()
  else if (event.key === 'End') items.at(-1)?.focus()
  else {
    const direction = event.key === 'ArrowUp' ? -1 : 1
    items[(index + direction + items.length) % items.length]?.focus()
  }
}

function contextCreate(kind: 'folder' | 'page') {
  const target = contextTarget.value
  closeContextMenu(true)
  selectFolder(target?.kind === 'folder' ? target.folder.id : null)
  void openCreate(kind)
}

function contextOpenPage() {
  const target = contextTarget.value
  closeContextMenu(true)
  if (target?.kind === 'page') void router.push({ name: 'workspace', params: { pageId: target.id } })
}

async function openRenameDialog() {
  const target = contextTarget.value
  closeContextMenu(true)
  if (!target || target.kind === 'root' || busy.value || pageActionBusy.value || reordering.value) return
  if (target.kind === 'page' && target.id === pageId.value && pageEditor.value && !pageEditor.value.canRenamePage()) {
    pageActionError.value = 'Save your changes before renaming this page.'
    return
  }
  pageActionError.value = ''
  pageActionNotice.value = ''
  renameTarget.value = target
  renameName.value = target.kind === 'folder' ? target.folder.name : target.label
  renameError.value = ''
  await nextTick()
  renameDialog.value?.showModal()
  renameInput.value?.select()
}

async function submitRename() {
  const target = renameTarget.value
  const value = renameName.value.trim()
  if (!target || !value || busy.value || pageActionBusy.value || reordering.value) return
  if (value === (target.kind === 'folder' ? target.folder.name : target.label)) {
    renameDialog.value?.close()
    return
  }

  pageActionBusy.value = true
  renameError.value = ''
  try {
    if (target.kind === 'folder') {
      const renamed = await renameFolder(target.folder.id, { name: value })
      folders.value = folders.value.map(folder => folder.id === renamed.id ? renamed : folder)
      pageActionNotice.value = 'Folder renamed.'
    } else {
      const page = currentPage.value?.id === target.id ? currentPage.value : await loadPage(target.id, workspaceRequest.signal)
      const renamed = await renamePage(target.id, { title: value, revision: page.revision })
      upsertPage(renamed)
      if (currentPage.value?.id === renamed.id) currentPage.value = renamed
      pageActionNotice.value = 'Page renamed.'
    }
    renameDialog.value?.close()
  } catch (cause) {
    renameError.value = cause instanceof Error ? cause.message : 'Could not rename the item.'
  } finally {
    pageActionBusy.value = false
  }
}

async function contextItemAction(action: ItemAction) {
  const target = contextTarget.value
  closeContextMenu(true)
  if (!target || busy.value || pageActionBusy.value || reordering.value) return
  if (target.kind === 'folder') {
    await changeFolder(action, target.folder)
  } else if (target.kind === 'page') {
    pageActionBusy.value = true
    pageActionError.value = ''
    pageActionNotice.value = ''
    let page: Page
    try {
      page = currentPage.value?.id === target.id ? currentPage.value : await loadPage(target.id, workspaceRequest.signal)
    } catch (cause) {
      if (!workspaceRequest.signal.aborted) {
        pageActionError.value = cause instanceof Error ? cause.message : 'Could not load the page.'
      }
      return
    } finally {
      pageActionBusy.value = false
    }
    await changePage(action, page)
  }
}

function insideFolder(folderId: string | null, ancestorId: string) {
  while (folderId) {
    if (folderId === ancestorId) return true
    folderId = folders.value.find((folder) => folder.id === folderId)?.parent_id ?? null
  }
  return false
}

async function openDeleteDialog(target: NonNullable<typeof deleteTarget.value>) {
  deleteTarget.value = target
  await nextTick()
  deleteDialog.value?.showModal()
}

function confirmDelete() {
  const target = deleteTarget.value
  deleteDialog.value?.close()
  if (target?.kind === 'folder') void changeFolder('delete', target.folder, true)
  if (target?.kind === 'page') void changePage('delete', target.page, true)
}

async function changeFolder(action: ItemAction, folder: Folder, confirmed = false) {
  if (busy.value || reordering.value || pageActionBusy.value) return
  if (action === 'delete' && !confirmed) {
    await openDeleteDialog({ kind: 'folder', folder })
    return
  }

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
      selectFolder(folder.id)
      archiveOpen.value = false
    }
    applyWorkspace(await loadWorkspace(workspaceRequest.signal))
  } catch (cause) {
    pageActionError.value = cause instanceof Error ? cause.message : 'Could not change the folder.'
  } finally {
    busy.value = false
  }
}

async function changePage(action: ItemAction, page = currentPage.value, confirmed = false) {
  if (!page || pageActionBusy.value || busy.value || reordering.value) return
  if (page.id === pageId.value && pageEditor.value && !pageEditor.value.canChangePageStatus()) {
    pageActionError.value = 'Save your changes and return to View mode before archiving or deleting this page.'
    return
  }
  if (action === 'delete' && !confirmed) {
    await openDeleteDialog({ kind: 'page', page })
    return
  }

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
        selectFolder(changed.folder_id)
        archiveOpen.value = false
      }
    }
    if (action !== 'restore' && pageId.value === page.id) {
      await router.replace({ name: 'workspace', params: { pageId: '' } })
    }
  } catch (cause) {
    pageActionError.value = cause instanceof Error ? cause.message : 'Could not change the page.'
  } finally {
    pageActionBusy.value = false
  }
}
</script>

<template>
  <main class="w-full px-3 sm:px-4 sm:py-6">
    <header class="sticky top-0 z-30 flex min-h-16 flex-wrap items-center justify-between gap-x-3 gap-y-1 py-2 border-b border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950">
      <div class="flex flex-wrap items-center gap-3">
        <button v-if="!loading && !workspaceError" type="button"
          class="inline-flex items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800"
          :aria-label="navigatorOpen ? 'Hide navigator' : 'Show navigator'"
          :data-tooltip="navigatorOpen ? 'Hide navigator' : 'Show navigator'"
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
      <div class="flex w-full flex-wrap items-center justify-between gap-1 min-[30rem]:w-auto min-[30rem]:gap-2">
        <button v-if="searchAvailable" type="button" aria-label="Search workspace" aria-haspopup="dialog"
          aria-controls="workspace-search" aria-keyshortcuts="Meta+K Control+K" data-tooltip="Search workspace (⌘K / Ctrl+K)"
          class="inline-flex shrink-0 items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800"
          @click="openSearch">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" class="size-5">
            <circle cx="10.5" cy="10.5" r="6.5" /><path d="m16 16 4 4" />
          </svg>
        </button>
        <RouterLink v-if="showDesktopDownload" :to="{ name: 'desktop-download' }"
          class="text-sm font-medium hover:underline">Download desktop app</RouterLink>
        <RouterLink v-if="!loading && !signedOut" :to="{ name: 'profile' }"
          aria-label="Profile and settings" data-tooltip="Profile and settings"
          class="inline-flex shrink-0 items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <circle cx="12" cy="8" r="3.5" />
            <path d="M5 20v-1a5 5 0 0 1 5-5h4a5 5 0 0 1 5 5v1" />
          </svg>
        </RouterLink>
        <RouterLink :to="{ name: 'markdown-help' }" target="_blank" rel="noopener"
          aria-label="Editor help (opens in a new tab)" data-tooltip="Editor help (opens in a new tab)"
          class="inline-flex shrink-0 items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <circle cx="12" cy="12" r="9" />
            <path d="M9.5 9a2.5 2.5 0 1 1 4.4 1.6c-1 1.1-1.9 1.3-1.9 2.9M12 17h.01" />
          </svg>
        </RouterLink>
        <ThemeToggle />
        <button v-if="currentPage" type="button"
          class="inline-flex shrink-0 items-center justify-center rounded-md p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800"
          :aria-label="outlineOpen ? 'Hide table of contents' : 'Show table of contents'"
          :data-tooltip="outlineOpen ? 'Hide table of contents' : 'Show table of contents'"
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
      <RouterLink v-if="signedOut" :to="{ name: 'profile' }" class="mt-2 inline-block underline">Sign in</RouterLink>
    </div>

    <div v-else class="workspace-layout py-4"
      :class="{ 'navigator-open': navigatorOpen, 'outline-open': outlineOpen, 'sidebar-resizing': sidebarDrag }"
      :style="{ '--navigator-size': sidebarWidths.navigator + 'px', '--outline-size': sidebarWidths.outline + 'px' }">
      <div id="workspace-navigator" class="workspace-pane navigator-pane" :class="{ 'pane-open': navigatorOpen }"
        :inert="!navigatorOpen" :aria-hidden="!navigatorOpen">
        <div class="min-h-0 min-w-0 overflow-hidden">
          <aside class="space-y-5 rounded-xl bg-slate-50 dark:bg-slate-900 p-4" aria-label="Workspace navigation">
            <template v-if="archiveOpen">
              <div class="border-b border-slate-200 pb-3 dark:border-slate-800">
                <button type="button" class="workspace-item text-sm"
                  :disabled="busy" @click="archiveOpen = false; creating = null">
                  <span class="flex items-center gap-2">
                    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                      stroke-linecap="round" stroke-linejoin="round" class="size-4 shrink-0">
                      <path d="M19 12H5m7-7-7 7 7 7" />
                    </svg>
                    Back to workspace
                  </span>
                </button>
              </div>
              <nav aria-label="Archived folders">
                <h2 class="text-sm font-semibold">Archived folders</h2>
                <p v-if="archivedFolders.length === 0" class="mt-2 text-sm text-slate-600 dark:text-slate-400">No archived folders.</p>
                <ul v-else class="mt-2 max-h-64 overflow-auto text-sm">
                  <li v-for="folder in archivedFolders" :key="folder.id"
                    @contextmenu="openContextMenu($event, { kind: 'folder', folder })"
                    @keydown="openContextMenu($event, { kind: 'folder', folder })">
                    <button type="button" class="workspace-item" :disabled="busy || pageActionBusy"
                      :id="`workspace-archived-folder-${folder.id}`" aria-haspopup="menu"
                      @click="showContextMenu({ kind: 'folder', folder }, $event.currentTarget as HTMLElement)">{{ folder.name }}</button>
                  </li>
                </ul>
              </nav>
              <nav aria-label="Archived pages">
                <h2 class="text-sm font-semibold">Archived pages</h2>
                <p v-if="archivedPages.length === 0" class="text-sm text-slate-600 dark:text-slate-400">No archived pages.</p>
                <ul v-else class="max-h-64 overflow-auto text-sm">
                  <li v-for="page in [...archivedPages].sort((a, b) => a.title.localeCompare(b.title))" :key="page.id"
                    @contextmenu="openContextMenu($event, { kind: 'page', id: page.id, label: page.title, archived: true })"
                    @keydown="openContextMenu($event, { kind: 'page', id: page.id, label: page.title, archived: true })">
                    <RouterLink :to="{ name: 'workspace', params: { pageId: page.id } }" class="workspace-item">
                      {{ page.title }}
                    </RouterLink>
                  </li>
                </ul>
              </nav>
            </template>
            <template v-else>
              <p v-if="reorderError" class="text-sm text-red-800 dark:text-red-300" role="alert">{{ reorderError }}</p>
              <div class="flex items-center gap-1 border-b border-slate-200 pb-3 dark:border-slate-800">
                <button type="button"
                  class="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm font-medium
                    text-slate-600 hover:bg-slate-200 aria-pressed:bg-slate-200 aria-pressed:text-slate-950
                    dark:text-slate-300 dark:hover:bg-slate-700 dark:aria-pressed:bg-slate-700 dark:aria-pressed:text-slate-100"
                  :class="dropClass(null)" :aria-pressed="activeFolder === null"
                  aria-label="Workspace top level"
                  @click="selectFolder(null); createMenuOpen = false"
                  @contextmenu="openContextMenu($event, { kind: 'root' })"
                  @keydown="openContextMenu($event, { kind: 'root' })"
                  @dragover="dragOver($event, { kind: 'folder', id: null, parent: null })"
                  @dragleave="dragLeave($event, null)"
                  @drop="dropItem($event, { kind: 'folder', id: null, parent: null })">
                  <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                    stroke-linecap="round" stroke-linejoin="round" class="size-4 shrink-0">
                    <path d="m3 10 9-7 9 7M5 9v11h14V9M10 20v-6h4v6" />
                  </svg>
                  <span class="truncate">{{ dragged && dragged.parent !== null ? 'Drop at top level' : 'Workspace' }}</span>
                </button>
                <button ref="createButton" type="button" aria-label="Create new item" data-tooltip="Create new item"
                  :aria-expanded="createMenuOpen" aria-controls="workspace-create-options"
                  class="grid size-8 shrink-0 place-items-center rounded-md hover:bg-slate-200 dark:hover:bg-slate-700"
                  :disabled="busy || reordering" @click="createMenuOpen = !createMenuOpen"
                  @keydown.esc.stop="createMenuOpen = false">
                  <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
                    stroke-linecap="round" class="size-4"><path d="M12 5v14M5 12h14" /></svg>
                </button>
              </div>
              <div v-show="createMenuOpen" id="workspace-create-options"
                @keydown.esc.stop="createMenuOpen = false; createButton?.focus()"
                class="-mt-3 rounded-lg border border-slate-200 bg-white p-1 text-sm dark:border-slate-700 dark:bg-slate-800">
                <button type="button" class="workspace-item" @click="openCreate('page')">Create new page</button>
                <button type="button" class="workspace-item" @click="openCreate('folder')">Create new folder</button>
              </div>
              <form v-if="creating" class="-mt-2 space-y-2 text-sm" @submit.prevent="create">
                <p class="truncate text-slate-600 dark:text-slate-400">Create in {{ createDestination }}</p>
                <label :for="`workspace-${creating}-name`" class="block font-medium">{{ creating === 'page' ? 'Page title' : 'Folder name' }}</label>
                <input :id="`workspace-${creating}-name`" v-model="name" required maxlength="120" :disabled="busy"
                  class="w-full rounded-md border border-slate-300 bg-white px-2 py-1.5 dark:border-slate-600 dark:bg-slate-950">
                <p v-if="createError" class="text-red-800 dark:text-red-300" role="alert">{{ createError }}</p>
                <div class="flex gap-2">
                  <button type="submit" class="workspace-button bg-slate-900 text-white dark:bg-slate-200 dark:text-slate-950"
                    :disabled="busy || reordering || !name.trim()">Create</button>
                  <button type="button" class="px-2" :disabled="busy" @click="creating = null; createButton?.focus()">Cancel</button>
                </div>
              </form>
              <nav aria-label="Folders and pages" class="-mt-3 max-h-[min(52vh,32rem)] overflow-y-auto lg:max-h-none lg:overflow-visible">
                <p v-if="!navigationRows.length" class="px-2 py-1.5 text-sm text-slate-600 dark:text-slate-400">No folders or pages yet.</p>
                <ul v-else class="space-y-0.5 text-sm">
                  <li v-for="row in navigationRows" :key="`${row.kind}:${row.id}`"
                    :id="row.kind === 'folder' ? `workspace-folder-${row.id}` : undefined"
                    class="flex min-w-0 items-stretch rounded-md"
                    :class="[dropClass(row.id), {
                      'opacity-40': dragged?.id === row.id,
                      'bg-slate-200 font-medium dark:bg-slate-700': row.kind === 'folder' && activeFolder === row.id,
                    }]"
                    :style="{ paddingInlineStart: `${Math.min(row.depth, 5) * 0.65}rem` }"
                    :draggable="canReorder()"
                    @contextmenu="openContextMenu($event, row.kind === 'folder' ? row : { kind: 'page', id: row.id, label: row.label, archived: false })"
                    @keydown="openContextMenu($event, row.kind === 'folder' ? row : { kind: 'page', id: row.id, label: row.label, archived: false })"
                    @dragstart="startDrag($event, row, row.label)" @dragend="clearDrag"
                    @dragover="dragOver($event, row)" @dragleave="dragLeave($event, row.id)" @drop="dropItem($event, row)">
                    <template v-if="row.kind === 'folder'">
                      <button type="button" class="flex min-w-0 flex-1 items-center gap-1 rounded-md px-1 py-1.5 text-left
                        hover:bg-slate-200 dark:hover:bg-slate-700"
                        :aria-expanded="expandedFolders.has(row.id)" :disabled="busy"
                        @click="toggleFolder(row.id); createMenuOpen = false">
                        <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"
                          stroke-linecap="round" stroke-linejoin="round" class="size-3 shrink-0 text-slate-500 dark:text-slate-400"
                          :class="{ 'rotate-90': expandedFolders.has(row.id) }"><path d="m6 4 4 4-4 4" /></svg>
                        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                          stroke-linecap="round" stroke-linejoin="round" class="size-4 shrink-0 text-slate-500 dark:text-slate-400">
                          <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
                        </svg>
                        <span class="truncate">{{ row.label }}</span>
                      </button>
                      <button type="button" aria-haspopup="menu" :aria-label="`Actions for ${row.label}`" data-tooltip="Folder actions"
                        class="grid w-7 shrink-0 place-items-center rounded-md text-slate-500 hover:bg-slate-200 dark:text-slate-400 dark:hover:bg-slate-600"
                        :disabled="busy || pageActionBusy || reordering" @click="showContextMenu(row, $event.currentTarget as HTMLElement)">
                        <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" class="size-4">
                          <circle cx="5" cy="12" r="1.75" /><circle cx="12" cy="12" r="1.75" /><circle cx="19" cy="12" r="1.75" />
                        </svg>
                      </button>
                    </template>
                    <RouterLink v-else :to="{ name: 'workspace', params: { pageId: row.id } }"
                      class="workspace-tree-page" :draggable="false">
                      <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                        stroke-linecap="round" stroke-linejoin="round" class="size-4 shrink-0 text-slate-500 dark:text-slate-400">
                        <path d="M6 3h8l4 4v14H6zM14 3v5h4M9 12h6M9 16h6" />
                      </svg>
                      <span class="truncate">{{ row.label }}</span>
                    </RouterLink>
                  </li>
                </ul>
              </nav>
              <nav aria-label="Shared with me" class="space-y-2 border-t border-slate-200 pt-3 dark:border-slate-800">
                <h2 class="px-2 text-sm font-semibold">Shared with me</h2>
                <p v-if="!sharedItems.length" class="px-2 text-sm text-slate-600 dark:text-slate-400">No shared items</p>
                <ul v-else class="space-y-0.5">
                  <li v-for="{ item, depth } in sharedRows" :key="item.id"
                    :style="{ paddingInlineStart: Math.min(depth, 8) * 12 + 'px' }">
                    <button v-if="item.is_folder" type="button" class="workspace-item text-sm"
                      :class="{ 'bg-slate-100 dark:bg-slate-800': selectedSharedFolder === item.id }"
                      :aria-expanded="expandedSharedFolders.has(item.id)" @click="openSharedFolder(item.id)">
                      <span class="flex items-center gap-2">
                        <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"
                          stroke-linecap="round" stroke-linejoin="round" class="size-3 shrink-0 text-slate-500 dark:text-slate-400"
                          :class="{ 'rotate-90': expandedSharedFolders.has(item.id) }"><path d="m6 4 4 4-4 4" /></svg>
                        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                          stroke-linecap="round" stroke-linejoin="round" class="size-4 shrink-0 text-slate-500 dark:text-slate-400">
                          <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
                        </svg>
                        <span class="truncate">{{ item.label }}</span>
                        <span v-if="!item.parent_id" class="ml-auto shrink-0 truncate text-xs text-slate-500 dark:text-slate-400">{{ item.owner_name }}</span>
                      </span>
                    </button>
                    <RouterLink v-else :to="{ name: 'workspace', params: { pageId: item.id } }"
                      class="workspace-item text-sm" active-class="bg-slate-100 dark:bg-slate-800">
                      <span class="flex items-center gap-2">
                        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                          stroke-linecap="round" stroke-linejoin="round" class="size-4 shrink-0 text-slate-500 dark:text-slate-400">
                          <path d="M6 3h8l4 4v14H6zM14 3v5h4M9 12h6M9 16h6" />
                        </svg>
                        <span class="truncate">{{ item.label }}</span>
                        <span v-if="!item.parent_id" class="ml-auto shrink-0 truncate text-xs text-slate-500 dark:text-slate-400">{{ item.owner_name }}</span>
                      </span>
                    </RouterLink>
                  </li>
                </ul>
              </nav>
              <div class="border-t border-slate-200 pt-3 dark:border-slate-800">
                <button type="button" class="workspace-item text-sm"
                  :disabled="busy" @click="archiveOpen = true; creating = null">
                  <span class="flex items-center gap-2">
                    Archive
                    <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
                      stroke-linecap="round" stroke-linejoin="round" class="ml-auto size-4 shrink-0">
                      <path d="M5 12h14m-7-7 7 7-7 7" />
                    </svg>
                  </span>
                </button>
              </div>
            </template>
          </aside>
        </div>
        <div v-if="navigatorOpen" class="sidebar-divider" role="separator" tabindex="0"
          aria-label="Resize workspace navigation" aria-orientation="vertical" aria-controls="workspace-navigator"
          :aria-valuemin="minSidebarWidth" :aria-valuemax="maxSidebarWidth" :aria-valuenow="sidebarWidths.navigator"
          @pointerdown="startSidebarResize('navigator', $event)" @pointermove="moveSidebarResize"
          @lostpointercapture="endSidebarResize" @keydown="resizeSidebarWithKey('navigator', $event)">
          <span class="sidebar-divider-line" aria-hidden="true"></span>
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
        <div v-if="outlineOpen" class="sidebar-divider" role="separator" tabindex="0"
          aria-label="Resize table of contents" aria-orientation="vertical" aria-controls="page-outline"
          :aria-valuemin="minSidebarWidth" :aria-valuemax="maxSidebarWidth" :aria-valuenow="sidebarWidths.outline"
          @pointerdown="startSidebarResize('outline', $event)" @pointermove="moveSidebarResize"
          @lostpointercapture="endSidebarResize" @keydown="resizeSidebarWithKey('outline', $event)">
          <span class="sidebar-divider-line" aria-hidden="true"></span>
        </div>
      </div>

      <section class="workspace-page min-w-0" aria-label="Page">
        <p v-if="pageActionNotice" class="mb-3 text-sm text-slate-600 dark:text-slate-400" role="status">{{ pageActionNotice }}</p>
        <p v-if="pageActionError" class="mb-3 text-sm text-red-800 dark:text-red-300" role="alert">{{ pageActionError }}</p>
        <p v-if="loadingPage" class="p-4 text-slate-600 dark:text-slate-400" role="status">Opening page…</p>
        <p v-else-if="pageError" class="p-4 text-red-800 dark:text-red-300" role="alert">{{ pageError }}</p>
        <Editor v-else-if="currentPage" ref="pageEditor" :key="`${currentPage.id}:${currentPage.archived}`" :page="currentPage"
          :folders="folderRows" :pages="pages" :initially-editing="initiallyEditing" :page-action-busy="pageActionBusy || busy || reordering" :moving-page="reordering"
          @headings="headings = $event" @active-heading="activeHeading = $event"
          @saved="updatePage" @page-action="changePage"
          @share="sharing = { kind: 'page', id: currentPage.id, label: currentPage.title }" />
        <p v-else class="p-4 text-slate-600 dark:text-slate-400">{{ selectedSharedFolder ? 'Select a page in this shared folder.' : 'Create a page or select one to start writing.' }}</p>
      </section>
    </div>
    <ShareDialog v-if="sharing" :target="sharing" @close="sharing = undefined" />
    <dialog id="workspace-search" ref="searchDialog" aria-label="Search workspace" @click.self="searchDialog?.close()"
      class="mx-auto mt-[min(16vh,8rem)] w-[calc(100%_-_2rem)] max-w-xl overflow-hidden rounded-2xl border border-slate-200 bg-white text-slate-900 shadow-2xl backdrop:bg-slate-950/40 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
      <form class="flex items-center gap-3 px-4 py-3" @submit.prevent="openSearchResult()">
        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
          stroke-linecap="round" class="size-5 shrink-0 text-slate-500 dark:text-slate-400">
          <circle cx="10.5" cy="10.5" r="6.5" /><path d="m16 16 4 4" />
        </svg>
        <input ref="searchInput" v-model="searchQuery" autofocus role="combobox" aria-label="Search folder names and page titles"
          aria-controls="workspace-search-results" :aria-expanded="searchResults.length > 0"
          :aria-activedescendant="selectedSearchResult && searchResultId(selectedSearchResult)"
          autocomplete="off" placeholder="Search folders and pages…"
          class="min-w-0 flex-1 bg-transparent py-1.5 text-lg outline-none"
          @keydown.down.prevent="moveSearchSelection(1)" @keydown.up.prevent="moveSearchSelection(-1)">
        <button type="button" aria-label="Close search" data-tooltip="Close search (Esc)"
          class="rounded-md border border-slate-200 px-2 py-1 text-xs text-slate-600 hover:bg-slate-100 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
          @click="searchDialog?.close()">Esc</button>
      </form>
      <ul v-show="searchResults.length" id="workspace-search-results" role="listbox" aria-label="Search results"
        class="max-h-[min(55dvh,28rem)] overflow-y-auto border-t border-slate-200 p-2 dark:border-slate-800">
        <li v-for="(item, index) in searchResults" :id="searchResultId(item)" :key="searchResultId(item)"
          role="option" :aria-selected="index === searchIndex"
          class="cursor-pointer rounded-lg px-3 py-2 aria-selected:bg-slate-100 dark:aria-selected:bg-slate-800"
          @mousemove="searchIndex = index" @mousedown.prevent @click="openSearchResult(item)">
          <span class="block truncate text-sm font-medium">{{ item.label }}</span>
          <span class="block truncate text-xs text-slate-600 dark:text-slate-400">
            {{ item.kind === 'folder' ? 'Folder' : 'Page' }} · {{ item.path }}
          </span>
        </li>
      </ul>
      <p v-if="searchQuery.trim() && !searchResults.length" role="status"
        class="border-t border-slate-200 px-4 py-5 text-sm text-slate-600 dark:border-slate-800 dark:text-slate-400">
        No matching folders or pages.
      </p>
    </dialog>
    <div ref="contextMenu" popover="manual" role="menu" :aria-label="`Actions for ${contextLabel}`"
      class="workspace-context-menu fixed inset-auto m-0 max-h-[calc(100dvh-1rem)] w-max min-w-40 max-w-[calc(100vw-1rem)] overflow-auto rounded-lg border border-slate-200 bg-white p-1 text-sm text-slate-900 shadow-lg dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100"
      @keydown="contextMenuKey" @contextmenu.prevent>
      <template v-if="contextTarget?.kind === 'page'">
        <button type="button" role="menuitem" tabindex="-1" class="workspace-item" @click="contextOpenPage">
          <PageActionIcon name="open" class="size-4" />
          Open
        </button>
      </template>
      <template v-if="contextTarget?.kind === 'root' || (contextTarget?.kind === 'folder' && !contextArchived)">
        <button type="button" role="menuitem" tabindex="-1" class="workspace-item" @click="contextCreate('page')">
          <PageActionIcon name="newPage" class="size-4" />
          New page
        </button>
        <button type="button" role="menuitem" tabindex="-1" class="workspace-item" @click="contextCreate('folder')">
          <PageActionIcon name="newFolder" class="size-4" />
          New folder
        </button>
      </template>
      <template v-if="contextTarget && contextTarget.kind !== 'root'">
        <div v-if="!contextArchived || contextTarget.kind === 'page'" role="separator"
          class="my-1 border-t border-slate-200 dark:border-slate-800"></div>
        <button v-if="!contextArchived" type="button" role="menuitem" tabindex="-1" class="workspace-item" @click="shareContextItem">
          <PageActionIcon name="share" class="size-4" />
          Share
        </button>
        <button type="button" role="menuitem" tabindex="-1" class="workspace-item" @click="openRenameDialog">
          <PageActionIcon name="rename" class="size-4" />
          Rename
        </button>
        <button type="button" role="menuitem" tabindex="-1" class="workspace-item"
          @click="contextItemAction(contextArchived ? 'restore' : 'archive')">
          <PageActionIcon :name="contextArchived ? 'restore' : 'archive'" class="size-4" />
          {{ contextArchived ? 'Restore' : 'Archive' }}
        </button>
        <button type="button" role="menuitem" tabindex="-1" class="workspace-item text-red-800 dark:text-red-300"
          @click="contextItemAction('delete')">
          <PageActionIcon name="delete" class="size-4" />
          Delete
        </button>
      </template>
    </div>
    <dialog ref="renameDialog" aria-labelledby="rename-title"
      @cancel="pageActionBusy && $event.preventDefault()" @close="renameTarget = undefined"
      class="m-auto w-[calc(100%_-_2rem)] max-w-sm rounded-2xl border border-slate-200 bg-white text-slate-900 shadow-2xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
      <form v-if="renameTarget" class="space-y-4 p-5" @submit.prevent="submitRename">
        <h2 id="rename-title" class="text-lg font-semibold">Rename {{ renameTarget.kind }}</h2>
        <div class="space-y-1 text-sm">
          <label for="workspace-rename" class="block font-medium">{{ renameTarget.kind === 'page' ? 'Page title' : 'Folder name' }}</label>
          <input id="workspace-rename" ref="renameInput" v-model="renameName" required maxlength="120" autofocus
            :disabled="pageActionBusy"
            class="w-full rounded-md border border-slate-300 bg-white px-2 py-1.5 dark:border-slate-600 dark:bg-slate-950">
        </div>
        <p v-if="renameError" class="text-sm text-red-800 dark:text-red-300" role="alert">{{ renameError }}</p>
        <div class="flex justify-end gap-2">
          <button type="button" class="workspace-button text-sm" :disabled="pageActionBusy"
            @click="renameDialog?.close()">Cancel</button>
          <button type="submit" class="workspace-button bg-slate-900 text-sm text-white dark:bg-slate-200 dark:text-slate-950"
            :disabled="pageActionBusy || !renameName.trim()">{{ pageActionBusy ? 'Renaming…' : 'Rename' }}</button>
        </div>
      </form>
    </dialog>
    <dialog ref="deleteDialog" aria-labelledby="delete-title" aria-describedby="delete-description"
      @close="deleteTarget = null"
      class="m-auto w-[calc(100%_-_2rem)] max-w-sm rounded-2xl border border-slate-200 bg-white text-slate-900 shadow-2xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
      <div v-if="deleteTarget" class="p-5">
        <h2 id="delete-title" class="text-lg font-semibold">
          Delete {{ deleteTarget.kind }}?
        </h2>
        <p id="delete-description" class="mt-2 wrap-anywhere text-sm text-slate-600 dark:text-slate-400">
          <template v-if="deleteTarget.kind === 'folder'">
            “{{ deleteTarget.folder.name }}” and all its subfolders and pages will be permanently deleted.
          </template>
          <template v-else>
            “{{ deleteTarget.page.title }}” will be permanently deleted.
          </template>
          This cannot be undone.
        </p>
        <div class="mt-5 flex justify-end gap-2">
          <button type="button" class="workspace-button text-sm" autofocus @click="deleteDialog?.close()">Cancel</button>
          <button type="button"
            class="rounded-md bg-red-700 px-3 py-1.5 text-sm font-medium text-white hover:bg-red-800"
            @click="confirmDelete">Delete {{ deleteTarget.kind }}</button>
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

.workspace-pane > div:first-child > :first-child {
  margin-block-end: 1rem;
}

.outline-pane [aria-current="location"] {
  @apply bg-slate-200 dark:bg-slate-700 font-semibold text-slate-950 dark:text-slate-100;
}

.sidebar-divider {
  display: none;
}

@media (min-width: 64rem) {
  .workspace-layout {
    --navigator-width: 0rem;
    --outline-width: 0rem;
    min-height: calc(100dvh - 7rem);
    grid-template-areas: "navigator page outline";
    grid-template-columns: var(--navigator-width) minmax(0, 1fr) var(--outline-width);
    transition: grid-template-columns 200ms ease;
  }

  .workspace-layout.navigator-open {
    --navigator-width: var(--navigator-size);
  }

  .workspace-layout.outline-open {
    --outline-width: var(--outline-size);
  }

  .workspace-pane,
  .workspace-pane.pane-open {
    position: relative;
    display: block;
    align-self: stretch;
    overflow: clip;
    transition: opacity 160ms ease;
  }

  .workspace-pane::before {
    content: "";
    position: absolute;
    inset-block: 0;
    @apply rounded-xl bg-slate-50;
  }

  .workspace-pane {
    @variant dark {
      &::before {
        @apply bg-slate-900;
      }
    }
  }

  .navigator-pane::before {
    inset-inline: 0 1.5rem;
  }

  .outline-pane::before {
    inset-inline: 1.5rem 0;
  }

  .workspace-pane > div:first-child {
    position: sticky;
    top: 5rem;
  }

  .workspace-layout.sidebar-resizing {
    cursor: col-resize;
    user-select: none;
    transition: none;
  }

  .sidebar-divider {
    position: absolute;
    inset-block: 0;
    display: block;
    width: 1.5rem;
    cursor: col-resize;
    touch-action: none;
  }

  .sidebar-divider:focus {
    outline: none;
  }

  .sidebar-divider-line {
    position: absolute;
    inset-block: 0;
    inset-inline-start: 50%;
    width: 1px;
    @apply bg-slate-200 dark:bg-slate-800;
  }

  .sidebar-divider:hover .sidebar-divider-line,
  .sidebar-divider:active .sidebar-divider-line {
    @apply bg-slate-400 dark:bg-slate-600;
  }

  .sidebar-divider:focus-visible .sidebar-divider-line {
    @apply bg-slate-500 dark:bg-slate-400;
  }

  .navigator-pane .sidebar-divider {
    inset-inline-end: 0;
  }

  .outline-pane .sidebar-divider {
    inset-inline-start: 0;
  }

  .navigator-pane > div:first-child {
    width: var(--navigator-size);
    padding-inline-end: 1.5rem;
  }

  .outline-pane > div:first-child {
    width: var(--outline-size);
    padding-inline-start: 1.5rem;
  }

  .workspace-pane > div:first-child > :first-child {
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

.workspace-context-menu > .workspace-item {
  @apply flex items-center gap-2;
}

[draggable="true"] {
  cursor: grab;
}

.drop-before,
.drop-after,
.drop-inside {
  border-radius: 0.375rem;
}

.drop-before {
  box-shadow: inset 0 2px var(--color-sky-500);
}

.drop-after {
  box-shadow: inset 0 -2px var(--color-sky-500);
}

.drop-inside {
  box-shadow: inset 0 0 0 2px var(--color-sky-500);
}

.workspace-tree-page {
  @apply flex w-full min-w-0 items-center gap-1 rounded-md py-1.5 pl-5 pr-2 hover:bg-slate-200 dark:hover:bg-slate-700;
}

.workspace-item[aria-pressed="true"],
.workspace-item[aria-current="page"],
.workspace-tree-page[aria-current="page"] {
  @apply bg-slate-200 dark:bg-slate-700 font-medium text-slate-950 dark:text-slate-100;
}

.workspace-button {
  @apply rounded-md border border-slate-300 dark:border-slate-600 px-2 py-1.5 disabled:opacity-60;
}
</style>
