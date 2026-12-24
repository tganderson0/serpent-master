<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { Crepe } from '@milkdown/crepe'
import { commandsCtx, editorViewCtx } from '@milkdown/kit/core'
import {
  clearTextInCurrentBlockCommand,
  wrapInBlockTypeCommand,
} from '@milkdown/kit/preset/commonmark'
import { replaceAll } from '@milkdown/kit/utils'
import { callout, markdownDirectives } from './callout'
import { savePage, type Folder, type Page } from './workspaceApi'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'

const props = defineProps<{ page: Page; folders: { folder: Folder; path: string }[] }>()
const emit = defineEmits<{ saved: [page: Page] }>()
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

const dirty = computed(() =>
  title.value !== baseline.value.title ||
  (folderId.value || null) !== baseline.value.folder_id ||
  markdown.value !== baseline.value.markdown,
)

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

onBeforeRouteLeave(confirmNavigation)
onBeforeRouteUpdate((to, from) => to.params.pageId === from.params.pageId || confirmNavigation())

onMounted(async () => {
  window.addEventListener('beforeunload', warnBeforeUnload)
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
        },
      },
    },
  })
  editor.setReadonly(true)
  editor.editor.use(markdownDirectives).use(callout)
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
    if (file.size > 1 << 20) throw new Error('Markdown files must be 1 MiB or smaller.')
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
    <header v-if="!editing" class="flex flex-wrap items-center gap-3 border-b border-slate-200 pb-4">
      <h2 class="min-w-0 flex-1 break-words text-2xl font-semibold tracking-tight">{{ title }}</h2>
      <button ref="editButton" type="button" aria-label="Edit page" title="Edit page"
        class="rounded-md border border-slate-300 p-2 text-slate-700 hover:bg-slate-100 disabled:opacity-60"
        :disabled="!ready" @click="setEditing(true)">
        <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
          stroke-linecap="round" stroke-linejoin="round" class="size-5">
          <path d="M13.5 6.5l4 4M4 20l4.5-1 11-11a2.8 2.8 0 0 0-4-4l-11 11L4 20z" />
        </svg>
      </button>
      <button type="button" class="rounded-md border border-slate-300 px-3 py-1.5 text-sm disabled:opacity-60"
        :disabled="!ready" @click="downloadMarkdown">Download Markdown</button>
    </header>

    <form v-else class="space-y-3 border-b border-slate-200 pb-4" @submit.prevent="save">
      <div class="flex flex-wrap items-end gap-3">
        <label class="min-w-40 flex-1 text-sm font-medium">
          Page title
          <input v-model="title" required maxlength="120"
            class="mt-1 block w-full rounded-md border border-slate-300 px-3 py-1.5">
        </label>
        <label class="max-w-full text-sm font-medium">
          Folder
          <select v-model="folderId" class="mt-1 block max-w-60 rounded-md border border-slate-300 px-2 py-1.5">
            <option value="">Workspace root</option>
            <option v-for="{ folder, path } in folders" :key="folder.id" :value="folder.id">{{ path }}</option>
          </select>
        </label>
        <button type="submit" class="rounded-md bg-slate-900 px-3 py-1.5 text-sm text-white disabled:opacity-60"
          :disabled="!ready || !dirty || busy || opening || !title.trim()">{{ busy ? 'Saving…' : 'Save page' }}</button>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <button type="button" class="rounded-md border border-slate-300 px-3 py-1.5 text-sm disabled:opacity-60"
          :disabled="busy || opening" @click="setEditing(false)">View page</button>
        <input ref="fileInput" type="file" accept=".md,.markdown,text/markdown,text/plain" hidden @change="openMarkdown">
        <button type="button" class="rounded-md border border-slate-300 px-3 py-1.5 text-sm disabled:opacity-60"
          :disabled="busy || opening" @click="fileInput?.click()">Open Markdown</button>
      </div>
    </form>
    <p v-if="dirty || notice" class="mt-3 text-sm text-slate-600" role="status">{{ dirty ? 'Unsaved changes' : notice }}</p>
    <p v-if="error" class="mt-4 text-red-800" role="alert">{{ error }}</p>
    <p v-else-if="!ready" class="mt-4 text-slate-600" role="status">Loading editor…</p>
    <div ref="root" class="document-editor" />
  </div>
</template>

<style>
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

.document-editor .milkdown [data-callout] > :first-child {
  margin-block-start: 0;
}

.document-editor .milkdown [data-callout] > :last-child {
  margin-block-end: 0;
}
</style>
