<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import { Crepe } from '@milkdown/crepe'
import { commandsCtx, editorViewCtx } from '@milkdown/kit/core'
import {
  clearTextInCurrentBlockCommand,
  wrapInBlockTypeCommand,
} from '@milkdown/kit/preset/commonmark'
import { replaceAll } from '@milkdown/kit/utils'
import { callout, markdownDirectives } from './callout'
import { dndbeyondBlock, dndbeyondBlockView } from './beyondBlock'
import { youtubeBlock, youtubeBlockView } from './youtubeBlock'
import { jellyfinBlock, jellyfinBlockView } from './jellyfinBlock'
import { encounterBlock, encounterBlockView } from './encounterBlock'
import type { EncounterMonster } from './encounter'
import { headingLinks, type HeadingLink } from './headingLinks'
import { savePage, type Folder, type Page } from './workspaceApi'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'

const props = defineProps<{ page: Page; folders: { folder: Folder; path: string }[] }>()
const emit = defineEmits<{
  saved: [page: Page]
  headings: [items: HeadingLink[]]
  activeHeading: [id: string | null]
}>()
const route = useRoute()
const linkNotice = ref('')
const baseline = ref(props.page)
const title = ref(props.page.title)
const folderId = ref(props.page.folder_id ?? '')
const markdown = ref(props.page.markdown)
const busy = ref(false)
const opening = ref(false)
const notice = ref('')
const root = ref<HTMLElement>()
const fileInput = ref<HTMLInputElement>()
const editButton = ref<HTMLButtonElement>()
const ready = ref(false)
const editing = ref(false)
const error = ref('')
let editor: Crepe | undefined
let initialization: Promise<unknown> | undefined
let headingFrame: number | undefined
let documentObserver: ResizeObserver | undefined
let activeHeading: string | null = null

const dirty = computed(() =>
  title.value !== baseline.value.title ||
  (folderId.value || null) !== baseline.value.folder_id ||
  markdown.value !== baseline.value.markdown,
)

const encounterMonsters = shallowRef<EncounterMonster[]>([])
watch([ready, markdown], ([isReady]) => {
  if (!isReady) return
  const monsters = new Map<string, EncounterMonster>()
  editor?.editor.action(ctx => {
    const type = dndbeyondBlock.type(ctx)
    ctx.get(editorViewCtx).state.doc.descendants(node => {
      if (node.type !== type) return
      const { url, snapshot } = node.attrs
      if (snapshot && url && new URL(url).pathname.startsWith('/monsters/') && !monsters.has(url)) {
        monsters.set(url, { url, title: snapshot.title, body: snapshot.body })
      }
    })
  })
  encounterMonsters.value = [...monsters.values()]
})

function warnBeforeUnload(event: BeforeUnloadEvent) {
  if (!hasUnsavedChanges()) return
  event.preventDefault()
  event.returnValue = ''
}

function hasUnsavedChanges() {
  return busy.value || dirty.value || (ready.value && editor?.getMarkdown() !== baseline.value.markdown)
}

function confirmNavigation() {
  if (busy.value || opening.value) return false
  return !hasUnsavedChanges() || window.confirm('Leave this page and discard unsaved changes?')
}

function headingHash(id: string) {
  return `#${encodeURIComponent(id)}`
}

function headingElements() {
  return Array.from(root.value?.querySelectorAll<HTMLElement>('[data-heading-link]') ?? [])
}

function scrollToHeading(id: string) {
  headingElements().find((heading) => heading.id === id)?.scrollIntoView({ block: 'start' })
}

function trackActiveHeading() {
  if (headingFrame !== undefined) return
  headingFrame = window.requestAnimationFrame(() => {
    headingFrame = undefined
    const headings = headingElements()
    let current: string | null = headings[0]?.id ?? null
    const readingLine = 96
    for (const heading of headings) {
      if (heading.getBoundingClientRect().top > readingLine) break
      current = heading.id
    }

    const scrollableDistance = document.documentElement.scrollHeight - window.innerHeight
    if (scrollableDistance > 0 && window.scrollY >= scrollableDistance - 2) {
      current = headings.at(-1)?.id ?? null
    }
    if (current !== activeHeading) {
      activeHeading = current
      emit('activeHeading', current)
    }
  })
}

async function copyHeadingLink(id: string) {
  const url = new URL(window.location.href)
  url.hash = headingHash(id)
  linkNotice.value = ''
  try {
    await navigator.clipboard.writeText(url.href)
    linkNotice.value = 'Heading link copied.'
  } catch {
    linkNotice.value = 'Could not copy the heading link.'
  }
}

watch([ready, () => route.hash], ([isReady, hash]) => {
  if (!isReady) return
  if (hash) scrollToHeading(hash.slice(1))
  trackActiveHeading()
}, { flush: 'post' })

onBeforeRouteLeave(confirmNavigation)
onBeforeRouteUpdate((to, from) => to.params.pageId === from.params.pageId || confirmNavigation())

onMounted(async () => {
  window.addEventListener('beforeunload', warnBeforeUnload)
  window.addEventListener('scroll', trackActiveHeading, { passive: true })
  window.addEventListener('resize', trackActiveHeading)
  if (root.value) {
    documentObserver = new ResizeObserver(trackActiveHeading)
    documentObserver.observe(root.value)
  }
  editor = new Crepe({
    root: root.value,
    defaultValue: props.page.markdown,
    featureConfigs: {
      [Crepe.Feature.BlockEdit]: {
        buildMenu(builder) {
          builder.getGroup('text').addItem('callout', {
            label: 'Callout',
            icon: '<span aria-hidden="true">ⓘ</span>',
            onRun(ctx) {
              const commands = ctx.get(commandsCtx)
              commands.call(clearTextInCurrentBlockCommand.key)
              commands.call(wrapInBlockTypeCommand.key, { nodeType: callout.type(ctx) })
            },
          })
          builder.getGroup('text').addItem('youtube', {
            label: 'YouTube',
            icon: '<span aria-hidden="true">▶</span>',
            onRun(ctx) {
              ctx.get(commandsCtx).call(clearTextInCurrentBlockCommand.key)
              const view = ctx.get(editorViewCtx)
              view.dispatch(view.state.tr.replaceSelectionWith(youtubeBlock.type(ctx).create()).scrollIntoView())
            },
          })

          builder.getGroup('text').addItem('dndbeyond', {
            label: 'D&D Beyond',
            icon: '<span aria-hidden="true">⚄</span>',
            onRun(ctx) {
              ctx.get(commandsCtx).call(clearTextInCurrentBlockCommand.key)
              const view = ctx.get(editorViewCtx)
              view.dispatch(view.state.tr.replaceSelectionWith(dndbeyondBlock.type(ctx).create()).scrollIntoView())
            },
          })

          builder.getGroup('text').addItem('encounter', {
            label: 'Encounter',
            icon: '<span aria-hidden="true">⚔</span>',
            onRun(ctx) {
              ctx.get(commandsCtx).call(clearTextInCurrentBlockCommand.key)
              const view = ctx.get(editorViewCtx)
              view.dispatch(view.state.tr.replaceSelectionWith(encounterBlock.type(ctx).create()).scrollIntoView())
            },
          })

          builder.getGroup('text').addItem('jellyfin', {
            label: 'Jellyfin player',
            icon: '<span aria-hidden="true">♫</span>',
            onRun(ctx) {
              ctx.get(commandsCtx).call(clearTextInCurrentBlockCommand.key)
              const view = ctx.get(editorViewCtx)
              view.dispatch(view.state.tr.replaceSelectionWith(jellyfinBlock.type(ctx).create()).scrollIntoView())
            },
          })
        },
      },
    },
  })
  editor.setReadonly(true)
  editor.editor.use(markdownDirectives).use(callout).use(jellyfinBlock).use(jellyfinBlockView(editing))
    .use(dndbeyondBlock).use(dndbeyondBlockView(editing))
    .use(encounterBlock).use(encounterBlockView(editing, encounterMonsters))
    .use(youtubeBlock).use(youtubeBlockView(editing))
    .use(headingLinks((value) => {
      emit('headings', value)
      trackActiveHeading()
    }, copyHeadingLink))
  editor.on((listener) => listener.markdownUpdated((_ctx, value) => {
    markdown.value = value
  }))

  try {
    initialization = editor.create()
    await initialization
    editor.editor.action((ctx) => {
      const view = ctx.get(editorViewCtx)
      view.setProps({ attributes: { 'aria-label': 'Document' } })
    })
    markdown.value = editor.getMarkdown()
    baseline.value = { ...props.page, markdown: markdown.value }
    ready.value = true
  } catch {
    error.value = 'The editor could not start. Reload the page to try again.'
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', warnBeforeUnload)
  window.removeEventListener('scroll', trackActiveHeading)
  window.removeEventListener('resize', trackActiveHeading)
  documentObserver?.disconnect()
  if (headingFrame !== undefined) window.cancelAnimationFrame(headingFrame)
  const instance = editor
  if (instance && initialization) {
    void initialization.then(() => instance.destroy(), () => instance.destroy())
  }
})

async function setEditing(value: boolean) {
  if (!editor || !ready.value) return
  editor.setReadonly(!value)
  editing.value = value
  await nextTick()
  if (editing.value) {
    editor.editor.action((ctx) => ctx.get(editorViewCtx).focus())
  } else {
    editButton.value?.focus()
  }
}

async function openMarkdown(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !editor || !ready.value || opening.value || busy.value) return

  error.value = ''
  notice.value = ''
  opening.value = true
  try {
    if (file.size > 16 << 20) throw new Error('Markdown files must be 16 MiB or smaller.')
    const source = await file.text()
    editor.editor.action(replaceAll(source))
    markdown.value = editor.getMarkdown()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Could not open this Markdown file.'
  } finally {
    opening.value = false
  }
}

async function save() {
  if (!editor || !ready.value || busy.value || opening.value || !title.value.trim()) return

  const draft = {
    title: title.value,
    folder_id: folderId.value || null,
    markdown: editor.getMarkdown(),
    revision: baseline.value.revision,
  }
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const saved = await savePage(props.page.id, draft)
    baseline.value = saved
    if (title.value === draft.title) title.value = saved.title
    markdown.value = editor.getMarkdown()
    notice.value = 'Saved'
    emit('saved', saved)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Could not save the page.'
  } finally {
    busy.value = false
  }
}

function downloadMarkdown() {
  if (!editor || !ready.value) return

  const url = URL.createObjectURL(new Blob([editor.getMarkdown()], { type: 'text/markdown;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = 'document.md'
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
</script>

<template>
  <div>
    <div class="min-w-0">
      <header v-if="!editing" class="flex flex-wrap items-center gap-3 border-b border-slate-200 dark:border-slate-800 pb-4">
        <h2 class="min-w-0 flex-1 break-words text-2xl font-semibold tracking-tight">{{ title }}</h2>
        <button ref="editButton" type="button" aria-label="Edit page" title="Edit page"
          class="rounded-md border border-slate-300 dark:border-slate-600 p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-60"
          :disabled="!ready" @click="setEditing(true)">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="M13.5 6.5l4 4M4 20l4.5-1 11-11a2.8 2.8 0 0 0-4-4l-11 11L4 20z" />
          </svg>
        </button>
        <button type="button" aria-label="Download Markdown" title="Download Markdown"
          class="rounded-md border border-slate-300 dark:border-slate-600 p-2 text-slate-700 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-60"
          :disabled="!ready" @click="downloadMarkdown">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="M12 3v12m-4-4 4 4 4-4M4 16v4a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-4" />
          </svg>
        </button>
      </header>

      <form v-else class="space-y-3 border-b border-slate-200 dark:border-slate-800 pb-4" @submit.prevent="save">
        <div class="flex flex-wrap items-end gap-3">
          <label class="min-w-40 flex-1 text-sm font-medium">
            Page title
            <input v-model="title" required maxlength="120"
              class="mt-1 block w-full rounded-md border border-slate-300 dark:border-slate-600 px-3 py-1.5">
          </label>
          <label class="max-w-full text-sm font-medium">
            Folder
            <select v-model="folderId" class="mt-1 block max-w-60 rounded-md border border-slate-300 dark:border-slate-600 px-2 py-1.5">
              <option value="">Workspace root</option>
              <option v-for="{ folder, path } in folders" :key="folder.id" :value="folder.id">{{ path }}</option>
            </select>
          </label>
          <button type="submit" class="rounded-md bg-slate-900 dark:bg-slate-200 px-3 py-1.5 text-sm text-white dark:text-slate-950 disabled:opacity-60"
            :disabled="!ready || !dirty || busy || opening || !title.trim()">{{ busy ? 'Saving…' : 'Save page' }}</button>
        </div>
        <div class="flex flex-wrap items-center gap-3">
          <button type="button" class="rounded-md border border-slate-300 dark:border-slate-600 px-3 py-1.5 text-sm disabled:opacity-60"
            :disabled="busy || opening" @click="setEditing(false)">View page</button>
          <input ref="fileInput" type="file" accept=".md,.markdown,text/markdown,text/plain" hidden @change="openMarkdown">
          <button type="button" class="rounded-md border border-slate-300 dark:border-slate-600 px-3 py-1.5 text-sm disabled:opacity-60"
            :disabled="busy || opening" @click="fileInput?.click()">Open Markdown</button>
        </div>
      </form>
    </div>
    <div class="min-w-0">
      <p v-if="dirty || notice" class="mt-3 text-sm text-slate-600 dark:text-slate-400" role="status">{{ dirty ? 'Unsaved changes' : notice }}</p>
      <p v-if="error" class="mt-4 text-red-800 dark:text-red-300" role="alert">{{ error }}</p>
      <p v-else-if="!ready" class="mt-4 text-slate-600 dark:text-slate-400" role="status">Loading editor…</p>
      <p class="sr-only" role="status">{{ linkNotice }}</p>
      <div ref="root" class="document-editor" />
    </div>
  </div>
</template>

<style>
[data-theme="dark"] .document-editor .milkdown {
  --crepe-color-background: #020617;
  --crepe-color-on-background: #f1f5f9;
  --crepe-color-surface: #0f172a;
  --crepe-color-surface-low: #1e293b;
  --crepe-color-on-surface: #e2e8f0;
  --crepe-color-on-surface-variant: #cbd5e1;
  --crepe-color-outline: #64748b;
  --crepe-color-primary: #cbd5e1;
  --crepe-color-secondary: #334155;
  --crepe-color-on-secondary: #f1f5f9;
  --crepe-color-inverse: #e2e8f0;
  --crepe-color-on-inverse: #0f172a;
  --crepe-color-inline-code: #fca5a5;
  --crepe-color-error: #fca5a5;
  --crepe-color-hover: #1e293b;
  --crepe-color-selected: #334155;
  --crepe-color-inline-area: #1e293b;
}

.document-editor .milkdown .ProseMirror {
  min-height: 55vh;
  padding: 2.5rem clamp(2rem, 7vw, 5.5rem);
}

.document-editor .milkdown [data-callout] {
  margin-block: 1rem;
  padding: 0.65rem 1rem;
  border-inline-start: 3px solid #0f766e;
  border-radius: 0.35rem;
  background: #f0fdfa;
}

[data-theme="dark"] .document-editor .milkdown [data-callout] {
  border-inline-start-color: #2dd4bf;
  background: #042f2e;
}

.document-editor .milkdown [data-callout] > :first-child {
  margin-block-start: 0;
}

.document-editor .milkdown [data-callout] > :last-child {
  margin-block-end: 0;
}

.document-editor [data-heading-link] {
  scroll-margin-top: 5rem;
}

.document-editor .copy-heading-link {
  display: inline-flex;
  vertical-align: middle;
  margin-inline-start: 0.35rem;
  padding: 0.25rem;
  border-radius: 0.25rem;
  color: var(--crepe-color-on-surface-variant);
  cursor: pointer;
}

.document-editor .copy-heading-link:hover,
.document-editor .copy-heading-link:focus-visible {
  background: var(--crepe-color-hover);
}

@media (hover: hover) {
  .document-editor .copy-heading-link {
    opacity: 0;
  }

  .document-editor [data-heading-link]:hover .copy-heading-link,
  .document-editor .copy-heading-link:focus-visible {
    opacity: 1;
  }
}
</style>
