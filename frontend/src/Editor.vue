<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { LanguageDescription, LanguageSupport, StreamLanguage, syntaxHighlighting } from '@codemirror/language'
import { languages } from '@codemirror/language-data'
import { classHighlighter } from '@lezer/highlight'
import { Crepe } from '@milkdown/crepe'
import { commandsCtx, editorViewCtx, parserCtx, serializerCtx } from '@milkdown/kit/core'
import { TextSelection } from '@milkdown/kit/prose/state'
import {
  bulletListSchema,
  clearTextInCurrentBlockCommand,
  linkSchema,
  listItemSchema,
  orderedListSchema,
  wrapInBlockTypeCommand,
  toggleEmphasisCommand,
  toggleInlineCodeCommand,
  toggleStrongCommand,
  wrapInBulletListCommand,
  wrapInHeadingCommand,
  wrapInOrderedListCommand,
} from '@milkdown/kit/preset/commonmark'
import { extendListItemSchemaForTask } from '@milkdown/kit/preset/gfm'
import { $remark, replaceAll } from '@milkdown/kit/utils'
import { callout, calloutVariants, calloutView, markdownDirectives } from './callout'
import { dndbeyondBlock, dndbeyondBlockView } from './beyondBlock'
import { youtubeBlock, youtubeBlockView } from './youtubeBlock'
import { jellyfinBlock, jellyfinBlockView } from './jellyfinBlock'
import { encounterBlock, encounterBlockView } from './encounterBlock'
import type { EncounterMonster } from './encounter'
import { headingLinks, type HeadingLink } from './headingLinks'
import { useEditorSettings } from './stores/editorSettings'
import { loadPage, savePage, WorkspaceError, type Folder, type Page, type PageSummary } from './workspaceApi'
import { mergeMarkdown, mergeValue, type MergePart } from './pageMerge'
import SaveConflict from './SaveConflict.vue'
import PageActionIcon from './PageActionIcon.vue'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'

// An empty parser also clears highlighting when switching from another language.
const plainText = LanguageDescription.of({
  name: 'Text',
  alias: ['plain text', 'plaintext', 'txt'],
  support: new LanguageSupport(StreamLanguage.define({
    token(stream) {
      stream.skipToEnd()
      return null
    },
  })),
})

type MarkdownImageNode = {
  type: string
  title?: string | null
  children?: MarkdownImageNode[]
}

const normalizeImageCaptions = $remark('normalizeImageCaptions', () => () => {
  function visit(node: MarkdownImageNode) {
    // Crepe's image block requires a string caption, but remark uses null.
    if ((node.type === 'image' || node.type === 'image-block') && node.title == null) {
      node.title = ''
    }
    node.children?.forEach(visit)
  }
  return visit
})

// Milkdown 7.19's list parsers emit string spread values alongside boolean defaults.
const allowListSpreadStrings: Parameters<typeof listItemSchema.extendSchema>[0] = previous => ctx => {
  const schema = previous(ctx)
  return {
    ...schema,
    attrs: {
      ...schema.attrs,
      spread: { ...schema.attrs?.spread, validate: 'boolean|string' },
    },
  }
}

const props = defineProps<{
  page: Page
  pages: PageSummary[]
  initiallyEditing?: boolean
  embedded?: { autosave: boolean }
  pageActionBusy?: boolean
  movingPage?: boolean
  folders: { folder: Folder; path: string }[]
}>()
const emit = defineEmits<{
  ready: []
  close: []
  startupError: []
  saved: [page: Page]
  share: []
  pageAction: [action: 'archive' | 'restore' | 'delete']
  headings: [items: HeadingLink[]]
  activeHeading: [id: string | null]
}>()
const route = useRoute()
const router = useRouter()
const editorSettings = useEditorSettings()
const linkNotice = ref('')
const pageLinkDialog = ref<HTMLDialogElement>()
const pageLinkQuery = ref('')
const pageLinkError = ref('')
const pageLinkResults = computed(() => {
  const query = pageLinkQuery.value.trim().toLowerCase()
  const folderPaths = new Map(props.folders.map(({ folder, path }) => [folder.id, path]))
  return props.pages
    .filter(page => page.id !== props.page.id && page.title.toLowerCase().includes(query))
    .map(page => ({ page, path: folderPaths.get(page.folder_id ?? '') ?? 'Top level' }))
    .sort((a, b) => a.page.title.localeCompare(b.page.title) || a.path.localeCompare(b.path))
})
const baseline = ref(props.page)
const title = ref(props.page.title)
const folderId = ref(props.page.folder_id ?? '')
const markdown = ref(props.page.markdown)
const busy = ref(false)
const opening = ref(false)
const mayEdit = computed(() => props.page.access !== 'view')
type Draft = Pick<Page, 'title' | 'folder_id' | 'markdown' | 'revision'>
type MetadataConflict = {
  key: 'title' | 'folder_id'
  label: string
  yours: string
  latest: string
  yourLabel: string
  latestLabel: string
}
const conflict = shallowRef<{ latest: Page; draft: Draft; parts: MergePart[]; metadata: MetadataConflict[]; publish: boolean }>()
let conflictVersion = 0
const canStartEditing = computed(() =>
  mayEdit.value && !props.page.archived && ready.value && !busy.value && !opening.value && !props.pageActionBusy,
)
const root = ref<HTMLElement>()
const fileInput = ref<HTMLInputElement>()
const pageActionsButton = ref<HTMLButtonElement>()
const pageActionsDialog = ref<HTMLDialogElement>()
const unsavedChangesDialog = ref<HTMLDialogElement>()
const pendingNavigation = shallowRef<Promise<boolean>>()
let resolveNavigation: ((leave: boolean) => void) | undefined
const ready = ref(false)
const editing = ref(false)
const publishing = ref(false)
const saveNotice = ref('')
let saveNoticeTimer: number | undefined
const error = ref('')
const saveFailed = ref(false)
let editor: Crepe | undefined
let initialization: Promise<unknown> | undefined
let headingFrame: number | undefined
let documentObserver: ResizeObserver | undefined
let activeHeading: string | null = null

const dirty = computed(() =>
  title.value !== baseline.value.title ||
  (folderId.value || null) !== baseline.value.folder_id ||
  markdown.value.trimEnd() !== baseline.value.markdown.trimEnd(),
)
const canWritePage = computed(() =>
  mayEdit.value && !conflict.value && ready.value && !props.page.archived && !props.pageActionBusy && !busy.value && !opening.value &&
  !props.movingPage && !pendingNavigation.value && title.value.trim().length > 0,
)
const canSaveEdits = computed(() => editing.value && canWritePage.value && dirty.value)
const canPublish = computed(() => editing.value && canWritePage.value)
const canAutosave = computed(() =>
  (props.embedded?.autosave ?? editorSettings.autosave) && canWritePage.value && dirty.value && !saveFailed.value,
)

watch([title, folderId, markdown], () => { saveFailed.value = false })
watch([canAutosave, title, folderId, markdown], ([enabled], _previous, onCleanup) => {
  if (!enabled) return
  const timer = window.setTimeout(() => {
    if (!canAutosave.value || !editor) return
    const currentMarkdown = editor.getMarkdown()
    // Milkdown reports document changes asynchronously.
    if (currentMarkdown !== markdown.value) {
      markdown.value = currentMarkdown
      return
    }
    void save(currentMarkdown)
  }, 1500)
  onCleanup(() => window.clearTimeout(timer))
})
const canToggleViewTasks = computed(() =>
  mayEdit.value && !conflict.value && ready.value && !editing.value && !props.page.archived && !props.pageActionBusy &&
  !props.movingPage && !busy.value && !opening.value && !dirty.value,
)

watch(() => props.page, (page) => {
  const previous = baseline.value
  if (page.revision !== previous.revision + 1) return
  if (page.folder_id === previous.folder_id && page.title === previous.title) return
  if (title.value === previous.title) title.value = page.title
  if ((folderId.value || null) === previous.folder_id) folderId.value = page.folder_id ?? ''
  baseline.value = { ...previous, title: page.title, folder_id: page.folder_id, revision: page.revision }
})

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
  return !!conflict.value || busy.value || dirty.value || (ready.value && editor?.getMarkdown().trimEnd() !== baseline.value.markdown.trimEnd())
}

function canRenamePage() {
  return !opening.value && !hasUnsavedChanges()
}

function canChangePageStatus() {
  return !editing.value && canRenamePage()
}

defineExpose({ canChangePageStatus, canRenamePage })

function confirmNavigation() {
  if (busy.value || opening.value) return false
  if (!hasUnsavedChanges()) return true
  if (pendingNavigation.value) return pendingNavigation.value
  const dialog = unsavedChangesDialog.value
  if (!dialog) return false

  dialog.returnValue = ''
  dialog.showModal()
  pendingNavigation.value = new Promise<boolean>(resolve => {
    resolveNavigation = resolve
  })
  return pendingNavigation.value
}

function finishNavigation(leave: boolean) {
  resolveNavigation?.(leave)
  resolveNavigation = undefined
  pendingNavigation.value = undefined
}

function openPageLinkPicker() {
  pageLinkQuery.value = ''
  pageLinkError.value = ''
  pageLinkDialog.value?.showModal()
}

function insertPageLink(page: PageSummary) {
  if (!editing.value || busy.value || opening.value) return
  editor?.editor.action(ctx => {
    const view = ctx.get(editorViewCtx)
    const { selection, storedMarks, tr, schema } = view.state
    const link = linkSchema.type(ctx)
    if (!(selection instanceof TextSelection) || !selection.$from.sameParent(selection.$to) ||
      !selection.$from.parent.inlineContent || !selection.$from.parent.type.allowsMarkType(link)) {
      pageLinkError.value = 'Place the cursor in a text block or select text within one block.'
      return
    }

    const href = router.resolve({ name: 'workspace', params: { pageId: page.id } }).href
    const mark = link.create({ href })
    if (selection.empty) {
      const { $from } = selection
      const replacesQuery = $from.parent.textContent.startsWith('/') &&
        $from.parentOffset === $from.parent.content.size
      const start = replacesQuery ? $from.start() : selection.from
      const marks = mark.addToSet(storedMarks ?? $from.marks())
      tr.replaceWith(start, selection.to, schema.text(page.title, marks))
    } else {
      tr.addMark(selection.from, selection.to, mark)
    }
    tr.removeStoredMark(link)
    view.dispatch(tr.scrollIntoView())
    pageLinkDialog.value?.close()
    view.focus()
  })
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
  window.addEventListener('keydown', handlePageShortcut, true)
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
      [Crepe.Feature.CodeMirror]: {
        theme: syntaxHighlighting(classHighlighter),
        languages: [plainText, ...languages],
      },
      [Crepe.Feature.ImageBlock]: {
        onUpload(file) {
          // Store the image in the Markdown so it survives a browser reload.
          return new Promise<string>((resolve, reject) => {
            const reader = new FileReader()
            reader.onload = () => resolve(String(reader.result))
            reader.onerror = () => reject(reader.error)
            reader.readAsDataURL(file)
          })
        },
      },
      [Crepe.Feature.BlockEdit]: {
        buildMenu(builder) {
          builder.getGroup('text').addItem('page-link', {
            label: 'Link to page',
            icon: '<span aria-hidden="true">🔗</span>',
            onRun: openPageLinkPicker,
          })
          for (const [variant, { label, icon }] of Object.entries(calloutVariants)) {
            builder.getGroup('text').addItem(variant, {
              label,
              icon: `<span aria-hidden="true">${icon}</span>`,
              onRun(ctx) {
                const commands = ctx.get(commandsCtx)
                commands.call(clearTextInCurrentBlockCommand.key)
                commands.call(wrapInBlockTypeCommand.key, { nodeType: callout.type(ctx), attrs: { variant } })
              },
            })
          }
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
  editor.editor.use(bulletListSchema.extendSchema(allowListSpreadStrings))
    .use(orderedListSchema.extendSchema(allowListSpreadStrings))
    .use(extendListItemSchemaForTask.extendSchema(allowListSpreadStrings))
    .use(normalizeImageCaptions).use(markdownDirectives).use(callout).use(calloutView(editing))
    .use(jellyfinBlock).use(jellyfinBlockView(editing))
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
    if (props.initiallyEditing && !props.page.archived) await setEditing(true)
    emit('ready')
  } catch {
    error.value = 'The editor could not start. Reload the page to try again.'
    emit('startupError')
  }
})

onBeforeUnmount(() => {
  finishNavigation(false)
  window.clearTimeout(saveNoticeTimer)
  window.removeEventListener('beforeunload', warnBeforeUnload)
  window.removeEventListener('keydown', handlePageShortcut, true)
  window.removeEventListener('scroll', trackActiveHeading)
  window.removeEventListener('resize', trackActiveHeading)
  documentObserver?.disconnect()
  if (headingFrame !== undefined) window.cancelAnimationFrame(headingFrame)
  const instance = editor
  if (instance && initialization) {
    void initialization.then(() => instance.destroy(), () => instance.destroy())
  }
})

const touchFormats = [
  { label: 'Bold', symbol: 'B', style: 'font-bold', command: toggleStrongCommand },
  { label: 'Italic', symbol: 'I', style: 'font-serif italic', command: toggleEmphasisCommand },
  { label: 'Inline code', symbol: '</>', style: 'font-mono', command: toggleInlineCodeCommand },
  { label: 'Heading', symbol: 'H', style: 'font-semibold', command: wrapInHeadingCommand, level: 2 },
  { label: 'Bulleted list', symbol: '• ≡', command: wrapInBulletListCommand },
  { label: 'Numbered list', symbol: '1 ≡', command: wrapInOrderedListCommand },
] as const

function applyTouchFormat(format: typeof touchFormats[number]) {
  if (!editing.value || !canWritePage.value) return
  editor?.editor.action(ctx => {
    const commands = ctx.get(commandsCtx)
    if ('level' in format) commands.call(format.command.key, format.level)
    else commands.call(format.command.key)
    ctx.get(editorViewCtx).focus()
  })
}

async function closeEditor() {
  if (!props.embedded) {
    await setEditing(false)
  } else if (await confirmNavigation()) {
    emit('close')
  }
}

async function finishPublishing() {
  if (props.embedded) emit('close')
  else await setEditing(false)
}

async function setEditing(value: boolean) {
  if (!editor || !ready.value || (value && !mayEdit.value)) return
  if (value) pageActionsDialog.value?.close()
  editor.setReadonly(!value)
  editing.value = value
  await nextTick()
  if (editing.value) {
    editor.editor.action((ctx) => ctx.get(editorViewCtx).focus())
  } else {
    pageActionsButton.value?.focus()
  }
}

async function openMarkdown(event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file || !editor || !ready.value || opening.value || busy.value) return

  error.value = ''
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

async function toggleViewTask(event: MouseEvent) {
  if (!editor || !canToggleViewTasks.value || hasUnsavedChanges() ||
    event.button !== 0 || !(event.target instanceof Element)) return

  const label = event.target.closest('.label-wrapper')
  if (!label?.querySelector('.checked, .unchecked')) return
  const block = label.closest('.milkdown-list-item-block')
  const content = block?.querySelector(':scope > .list-item > .children > [data-content-dom]')
  if (!content) return

  await editor.editor.action(async (ctx) => {
    const view = ctx.get(editorViewCtx)
    const item = view.state.doc.resolve(view.posAtDOM(content, 0))
    const checked = item.parent.attrs.checked
    if (item.parent.type !== listItemSchema.type(ctx) || typeof checked !== 'boolean') return

    const pos = item.before()
    view.dispatch(view.state.tr.setNodeAttribute(pos, 'checked', !checked).setMeta('addToHistory', false))
    if (await save()) return

    view.dispatch(view.state.tr.setNodeAttribute(pos, 'checked', checked).setMeta('addToHistory', false))
    markdown.value = editor?.getMarkdown() ?? baseline.value.markdown
  })
}

function handlePageShortcut(event: KeyboardEvent) {
  if (event.isComposing || event.altKey || !(event.metaKey || event.ctrlKey)) return

  const key = event.key.toLowerCase()
  if (!editing.value && key === 'e' && !event.shiftKey && canStartEditing.value &&
    !event.defaultPrevented && !document.querySelector('dialog[open]')) {
    event.preventDefault()
    if (!event.repeat) void setEditing(true)
  } else if (editing.value && key === 's') {
    event.preventDefault()
    if (!event.repeat) void saveEdits(event.shiftKey)
  }
}

async function saveEdits(publish: boolean) {
  if (publish ? !canPublish.value : !canSaveEdits.value) return
  if (!hasUnsavedChanges()) {
    if (publish) await finishPublishing()
    return
  }

  window.clearTimeout(saveNoticeTimer)
  saveNotice.value = ''
  publishing.value = publish
  try {
    if (!await save(undefined, publish)) return
    if (publish) await finishPublishing()
    saveNotice.value = 'Page saved successfully.'
    saveNoticeTimer = window.setTimeout(() => { saveNotice.value = '' }, 4000)
  } finally {
    publishing.value = false
  }
}

async function save(markdownToSave?: string, publish = false) {
  if (!editor || !canWritePage.value) return
  return persist({
    title: title.value,
    folder_id: folderId.value || null,
    markdown: markdownToSave ?? editor.getMarkdown(),
    revision: baseline.value.revision,
  }, baseline.value, publish)
}

function metadataConflict(key: MetadataConflict['key'], yours: string, latest: string): MetadataConflict {
  const folderLabel = (id: string) => id
    ? props.folders.find(({ folder }) => folder.id === id)?.path ?? 'Folder'
    : 'Top level'
  return key === 'title'
    ? { key, label: 'Page title', yours, latest, yourLabel: yours, latestLabel: latest }
    : { key, label: 'Folder', yours, latest, yourLabel: folderLabel(yours), latestLabel: folderLabel(latest) }
}

async function persist(draft: Draft, base: Page, publish: boolean) {
  const instance = editor
  if (!instance || busy.value) return false
  busy.value = true
  instance.setReadonly(true)
  error.value = ''
  try {
    for (let attempt = 0; attempt < 4; attempt++) {
      let saved: Page
      try {
        saved = await savePage(props.page.id, draft)
      } catch (cause) {
        if (!(cause instanceof WorkspaceError) || cause.status !== 409) throw cause
        const latest = await loadPage(props.page.id)
        if (latest.archived) throw new Error('This page was archived while you were editing.')
        if (latest.access === 'view') throw new Error('You now have view access to this page.')
        latest.markdown = instance.editor.action(ctx =>
          ctx.get(serializerCtx)(ctx.get(parserCtx)(latest.markdown)))
        const mergedTitle = mergeValue(base.title, draft.title, latest.title)
        const mergedFolder = latest.access === 'owner'
          ? mergeValue(base.folder_id, draft.folder_id, latest.folder_id)
          : { value: latest.folder_id, conflict: false }
        const parts = mergeMarkdown(base.markdown, draft.markdown, latest.markdown)
        const metadata: MetadataConflict[] = []
        if (mergedTitle.conflict) metadata.push(metadataConflict('title', draft.title, latest.title))
        if (mergedFolder.conflict) metadata.push(metadataConflict('folder_id', draft.folder_id ?? '', latest.folder_id ?? ''))
        const mergedDraft = {
          title: mergedTitle.value, folder_id: mergedFolder.value, revision: latest.revision, markdown: draft.markdown,
        }
        if (metadata.length || parts.some(part => 'base' in part)) {
          conflictVersion++
          conflict.value = { latest, draft: mergedDraft, parts, metadata, publish }
          saveFailed.value = true
          return false
        }
        draft = { ...mergedDraft, markdown: parts.map(part => 'text' in part ? part.text : '').join('') }
        base = latest
        continue
      }

      conflict.value = undefined
      if (instance.getMarkdown() !== saved.markdown) instance.editor.action(replaceAll(saved.markdown))
      markdown.value = instance.getMarkdown()
      baseline.value = { ...saved, markdown: markdown.value }
      title.value = saved.title
      folderId.value = saved.folder_id ?? ''
      saveFailed.value = false
      emit('saved', saved)
      return true
    }
    throw new Error('The page kept changing during the save. Try again.')
  } catch (cause) {
    saveFailed.value = true
    error.value = cause instanceof Error ? cause.message : 'Could not save the page.'
    return false
  } finally {
    busy.value = false
    instance.setReadonly(!editing.value)
  }
}

async function resolveConflict(markdown: string, values: string[]) {
  const pending = conflict.value
  if (!pending) return
  const draft = { ...pending.draft, markdown }
  pending.metadata.forEach(({ key }, index) => {
    const value = values[index] ?? ''
    if (key === 'title') draft.title = value
    else draft.folder_id = value || null
  })
  if (await persist(draft, pending.latest, pending.publish)) {
    if (pending.publish) await finishPublishing()
    saveNotice.value = 'Merged page saved.'
    window.clearTimeout(saveNoticeTimer)
    saveNoticeTimer = window.setTimeout(() => { saveNotice.value = '' }, 4000)
  }
}

function dismissPageActions(event: MouseEvent) {
  const dialog = pageActionsDialog.value
  if (!dialog) return

  const bounds = dialog.getBoundingClientRect()
  if (event.clientX < bounds.left || event.clientX >= bounds.right ||
      event.clientY < bounds.top || event.clientY >= bounds.bottom) {
    dialog.close()
  }
}

function requestPageAction(action: 'archive' | 'restore' | 'delete') {
  pageActionsDialog.value?.close()
  emit('pageAction', action)
}

function downloadMarkdown() {
  if (!editor || !ready.value) return

  pageActionsDialog.value?.close()
  const url = URL.createObjectURL(new Blob([editor.getMarkdown()], { type: 'text/markdown;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = 'document.md'
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
</script>

<template>
  <div class="document-page">
    <div class="document-page-controls min-w-0">
      <header v-if="!editing" class="flex flex-wrap items-center gap-3 border-b border-slate-200 dark:border-slate-800 pb-4">
        <h2 class="min-w-0 flex-1 text-xl font-semibold tracking-tight [overflow-wrap:anywhere] sm:text-2xl">{{ title }}</h2>
        <span v-if="page.archived" class="text-sm text-slate-600 dark:text-slate-400">Archived</span>
        <button v-if="mayEdit && !page.archived" type="button" aria-label="Edit page"
          aria-keyshortcuts="Meta+E Control+E" data-tooltip="Edit page (⌘E / Ctrl+E)"
          class="page-action-icon border border-slate-300 dark:border-slate-600"
          :disabled="!canStartEditing" @click="setEditing(true)">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="m13.5 6.5 4 4M4 20l4.5-1 11-11a2.8 2.8 0 0 0-4-4l-11 11L4 20z" />
          </svg>
        </button>
        <button ref="pageActionsButton" type="button" aria-label="Page actions" aria-haspopup="dialog"
          data-tooltip="Page actions" class="page-action-icon border border-slate-300 dark:border-slate-600"
          :disabled="pageActionBusy" @click="pageActionsDialog?.showModal()">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" class="size-5">
            <circle cx="5" cy="12" r="1.75" />
            <circle cx="12" cy="12" r="1.75" />
            <circle cx="19" cy="12" r="1.75" />
          </svg>
        </button>
        <dialog ref="pageActionsDialog" aria-labelledby="page-actions-title" @click.self="dismissPageActions"
          class="m-auto w-[calc(100%_-_2rem)] max-w-sm rounded-2xl border border-slate-200 bg-white text-slate-900 shadow-2xl backdrop:bg-slate-950/50 backdrop:backdrop-blur-[2px] dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
          <div class="flex items-start justify-between gap-4 border-b border-slate-200 px-5 py-4 dark:border-slate-800">
            <div class="min-w-0">
              <h3 id="page-actions-title" class="text-lg font-semibold">Page actions</h3>
              <p class="truncate text-sm text-slate-600 dark:text-slate-400" :data-tooltip="title">{{ title }}</p>
            </div>
            <form method="dialog">
              <button type="submit" aria-label="Close" data-tooltip="Close" autofocus class="page-action-icon">
                <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" class="size-5">
                  <path d="m6 6 12 12M18 6 6 18" />
                </svg>
              </button>
            </form>
          </div>
          <div class="grid gap-1 p-2.5 text-sm">
            <button type="button" class="page-action-option"
              :disabled="!ready" @click="downloadMarkdown">
              <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5 shrink-0">
                <path d="M12 3v12m-4-4 4 4 4-4M4 16v4h16v-4" />
              </svg>
              Download Markdown
            </button>
            <button v-if="page.access === 'owner' && !page.archived" type="button" class="page-action-option"
              @click="pageActionsDialog?.close(); emit('share')">
              <PageActionIcon name="share" class="size-5" />
              Share
            </button>
            <button v-if="page.access === 'owner'" type="button" class="page-action-option"
              :disabled="dirty || busy || opening" @click="requestPageAction(page.archived ? 'restore' : 'archive')">
              <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5 shrink-0">
                <path v-if="page.archived" d="M4 11a8 8 0 1 1 2 6M4 5v6h6" />
                <path v-else d="M4 4h16v4H4zM6 8v12h12V8m-8 4h4" />
              </svg>
              {{ page.archived ? 'Restore' : 'Archive' }}
            </button>
            <div v-if="page.access === 'owner'" class="mt-1 border-t border-slate-200 pt-2 dark:border-slate-800">
              <button type="button" class="page-action-option text-red-800 dark:text-red-300"
                :disabled="dirty || busy || opening" @click="requestPageAction('delete')">
                <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5 shrink-0">
                  <path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5m4-5v5" />
                </svg>
                Delete
              </button>
            </div>
          </div>
        </dialog>
      </header>

      <form v-else class="space-y-3 border-b border-slate-200 dark:border-slate-800 pb-4" @submit.prevent="saveEdits(false)">
        <div class="flex flex-wrap items-end gap-3">
          <label class="min-w-40 flex-1 text-sm font-medium">
            Page title
            <input v-model="title" required maxlength="120" :disabled="publishing || busy"
              class="mt-1 block w-full rounded-md border border-slate-300 dark:border-slate-600 px-3 py-1.5">
          </label>
          <label v-if="page.access === 'owner'" class="max-w-full text-sm font-medium">
            Folder
            <select v-model="folderId" :disabled="publishing || busy" class="mt-1 block max-w-60 rounded-md border border-slate-300 dark:border-slate-600 px-2 py-1.5">
              <option value="">Top level</option>
              <option v-for="{ folder, path } in folders" :key="folder.id" :value="folder.id">{{ path }}</option>
            </select>
          </label>
        </div>
        <div class="flex flex-wrap items-center gap-3">
          <button type="button" class="page-edit-icon border-slate-300 dark:border-slate-600"
            aria-label="View page" data-tooltip="View page" :disabled="busy || opening" @click="closeEditor()">
            <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5">
              <path d="M2 12s3.6-6 10-6 10 6 10 6-3.6 6-10 6-10-6-10-6Z" />
              <circle cx="12" cy="12" r="2.5" />
            </svg>
          </button>
          <input ref="fileInput" type="file" accept=".md,.markdown,text/markdown,text/plain" hidden @change="openMarkdown">
          <button type="button" class="page-edit-icon border-slate-300 dark:border-slate-600"
            aria-label="Open Markdown" data-tooltip="Open Markdown" :disabled="busy || opening" @click="fileInput?.click()">
            <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5">
              <path d="M3 18V6a2 2 0 0 1 2-2h4l2 3h8a2 2 0 0 1 2 2v2M3 18l3-7h16l-3 7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
            </svg>
          </button>
          <button type="submit" class="page-edit-icon page-save-button page-save-continue"
            aria-label="Save and continue editing" aria-keyshortcuts="Meta+S Control+S"
            data-tooltip="Save and continue editing (⌘S / Ctrl+S)" :disabled="!canSaveEdits">
            <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5">
              <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h12l4 4v12a2 2 0 0 1-2 2Z" />
              <path d="M7 3v5h9V3M7 21v-8h10v8" />
            </svg>
          </button>
          <button type="button" class="page-edit-icon page-save-button page-save-publish"
            aria-label="Save &amp; publish" aria-keyshortcuts="Meta+Shift+S Control+Shift+S"
            data-tooltip="Save &amp; publish (⌘⇧S / Ctrl+Shift+S)" :disabled="!canPublish" @click="saveEdits(true)">
            <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" class="size-5">
              <path d="M10 18H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h11l3 3v5M6 2v5h8V2M6 18v-6h5" />
              <path d="M11 17s2.4-4 6-4 6 4 6 4-2.4 4-6 4-6-4-6-4Z" />
              <circle cx="17" cy="17" r="1.25" />
            </svg>
          </button>
          <span role="status" class="text-xs"
            :class="dirty && !busy ? 'font-medium text-amber-800 dark:text-amber-300' : 'text-slate-600 dark:text-slate-400'">
            {{ busy ? 'Saving…' : dirty ? 'Unsaved changes' : ready ? 'All changes saved' : '' }}
          </span>
        </div>
      </form>
      <SaveConflict v-if="conflict" :key="conflictVersion" :parts="conflict.parts" :metadata="conflict.metadata"
        :busy="busy" :error="error" @resolve="resolveConflict" @cancel="conflict = undefined; error = ''" />
      <dialog ref="unsavedChangesDialog" aria-labelledby="unsaved-changes-title"
        aria-describedby="unsaved-changes-description"
        @close="finishNavigation(unsavedChangesDialog?.returnValue === 'discard')"
        class="m-auto w-[calc(100%_-_2rem)] max-w-sm rounded-2xl border border-slate-200 bg-white p-5 text-slate-900 shadow-2xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
        <h3 id="unsaved-changes-title" class="text-lg font-semibold">Discard unsaved changes?</h3>
        <p id="unsaved-changes-description" class="mt-2 text-sm text-slate-600 dark:text-slate-400">
          Your edits will be lost if you leave this page.
        </p>
        <form method="dialog" class="mt-5 flex flex-wrap justify-end gap-2">
          <button type="submit" value="stay" autofocus
            class="rounded-md border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 dark:border-slate-600 dark:hover:bg-slate-800">
            Stay on page
          </button>
          <button type="submit" value="discard"
            class="rounded-md bg-red-700 px-3 py-1.5 text-sm font-medium text-white hover:bg-red-800">
            Discard changes
          </button>
        </form>
      </dialog>
      <dialog v-if="editing" ref="pageLinkDialog" aria-labelledby="page-link-title"
        class="m-auto w-[calc(100%_-_2rem)] max-w-md rounded-2xl border border-slate-200 bg-white p-5 text-slate-900 shadow-2xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
        <div class="flex items-center justify-between gap-4">
          <h3 id="page-link-title" class="text-lg font-semibold">Link to page</h3>
          <form method="dialog">
            <button type="submit" class="rounded-md border border-slate-300 px-3 py-1.5 text-sm dark:border-slate-600">Cancel</button>
          </form>
        </div>
        <label class="mt-4 block text-sm font-medium">
          Search by title
          <input v-model="pageLinkQuery" type="search" autofocus
            class="mt-1 block w-full rounded-md border border-slate-300 px-3 py-1.5 dark:border-slate-600">
        </label>
        <p v-if="pageLinkError" role="alert" class="mt-3 text-sm text-red-800 dark:text-red-300">{{ pageLinkError }}</p>
        <p v-if="!pageLinkResults.length" role="status" class="mt-3 text-sm text-slate-600 dark:text-slate-400">No matching pages.</p>
        <ul v-else class="mt-3 max-h-64 overflow-y-auto p-1">
          <li v-for="{ page: target, path } in pageLinkResults" :key="target.id">
            <button type="button" class="block w-full break-words rounded-md px-3 py-2 text-left text-sm hover:bg-slate-100 focus-visible:bg-slate-100 dark:hover:bg-slate-800 dark:focus-visible:bg-slate-800"
              @click="insertPageLink(target)">
              <span class="block font-medium">{{ target.title }}</span>
              <span class="block text-slate-600 dark:text-slate-400">{{ path }}</span>
            </button>
          </li>
        </ul>
      </dialog>
    </div>
    <div class="min-w-0">
      <div class="document-page-controls">
        <p v-if="dirty && !editing && !busy" class="mt-3 text-sm text-slate-600 dark:text-slate-400" role="status">Unsaved changes</p>
        <p v-if="error" class="mt-4 text-red-800 dark:text-red-300" role="alert">{{ error }}</p>
        <p v-else-if="!ready" class="mt-4 text-slate-600 dark:text-slate-400" role="status">Loading editor…</p>
        <p class="sr-only" role="status">{{ linkNotice }}</p>
      </div>
      <div v-if="embedded && editing" role="group" aria-label="Text formatting"
        class="document-page-controls sticky top-0 z-10 flex flex-wrap gap-1.5 border-b border-slate-200 bg-white py-2 dark:border-slate-800 dark:bg-slate-950">
        <button v-for="format in touchFormats" :key="format.label" type="button"
          :aria-label="format.label" :data-tooltip="format.label" :disabled="!canWritePage"
          class="page-edit-icon border-slate-300 dark:border-slate-600"
          @mousedown.prevent @click="applyTouchFormat(format)">
          <span aria-hidden="true" :class="'style' in format ? format.style : undefined">{{ format.symbol }}</span>
        </button>
      </div>
      <div ref="root" class="document-editor" :inert="publishing" :class="{ 'view-tasks-enabled': canToggleViewTasks }"
        @click.capture="toggleViewTask" />
    </div>
    <Teleport to="body">
      <div role="status" class="pointer-events-none fixed inset-x-4 bottom-4 z-50 flex justify-end">
        <p v-if="saveNotice"
          class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm font-medium text-emerald-900 shadow-lg dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100">
          {{ saveNotice }}
        </p>
      </div>
    </Teleport>
  </div>
</template>

<style>
.document-page {
  --document-gutter: clamp(1rem, 7vw, 5.5rem);
}

@media (width < 40rem) {
  .document-page {
    --document-gutter: 0.5rem;
  }
}

.document-page-controls {
  margin-inline: var(--document-gutter);
}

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
  overflow-wrap: anywhere;
  padding: 1.25rem var(--document-gutter) 2.5rem;
}

/* Stable token classes let existing blocks follow the app theme immediately. */
.document-editor .milkdown .milkdown-code-block {
  --crepe-color-surface: #f1f5f9;
  --crepe-color-secondary: #e2e8f0;
  --crepe-color-surface-low: #e2e8f0;
  --crepe-color-on-surface-variant: #334155;
  --code-muted: #475569;
  --code-line: #e2e8f0;
  --code-selection: #bfdbfe;
  --code-keyword: #6b21a8;
  --code-name: #1e40af;
  --code-string: #065f46;
  --code-value: #9a3412;
  --code-error: #991b1b;
  border-radius: 0.5rem;

  .cm-editor {
    color: var(--crepe-color-on-surface);
    font-size: 0.9375rem;
  }

  .cm-scroller {
    font-family: var(--crepe-font-code);
    line-height: 1.6;
  }

  .cm-gutters, .tok-comment, .tok-meta { color: var(--code-muted); }
  .tok-keyword, .tok-operator, .tok-macroName { color: var(--code-keyword); }
  .tok-definition, .tok-propertyName, .tok-typeName, .tok-className, .tok-link { color: var(--code-name); }
  .tok-string, .tok-string2, .tok-inserted, .tok-url { color: var(--code-string); }
  .tok-number, .tok-bool, .tok-atom, .tok-literal { color: var(--code-value); }
  .tok-invalid, .tok-deleted { color: var(--code-error); }

  .cm-activeLine, .cm-activeLineGutter { background: var(--code-line); }
  .cm-content { caret-color: currentColor; }
  .cm-cursor { border-left-color: var(--crepe-color-on-surface); }
  .cm-editor .cm-selectionBackground, .cm-content ::selection { background: var(--code-selection); }
  .tools .tools-button-group button { opacity: 1; }
}

[data-theme="dark"] .document-editor .milkdown .milkdown-code-block {
  --crepe-color-surface: #0f172a;
  --crepe-color-secondary: #334155;
  --crepe-color-surface-low: #1e293b;
  --crepe-color-on-surface-variant: #e2e8f0;
  --code-muted: #b6c4d6;
  --code-line: #1e293b;
  --code-selection: #304668;
  --code-keyword: #d8b4fe;
  --code-name: #93c5fd;
  --code-string: #86efac;
  --code-value: #fdba74;
  --code-error: #fca5a5;
}

.document-editor .milkdown .milkdown-code-block .language-button {
  opacity: 1;
}

.document-editor .milkdown .ProseMirror[contenteditable="false"] .language-button {
  cursor: default;
}

.document-editor .milkdown .ProseMirror[contenteditable="false"] .language-button .expand-icon {
  display: none;
}

.document-editor .milkdown .milkdown-code-block .language-list {
  height: auto;
  max-height: min(16rem, 40dvh);
}

.document-editor .milkdown .milkdown-image-inline,
.document-editor .milkdown .milkdown-image-block > .image-wrapper {
  min-width: 0;
  max-width: 100%;
}

.document-editor .milkdown .milkdown-image-block > .image-wrapper img {
  min-height: 0;
  object-fit: contain;
}

.document-editor.view-tasks-enabled .milkdown .label-wrapper :is(.checked, .unchecked) {
  cursor: pointer;
}

.document-editor .milkdown [data-callout] {
  --callout-border: #0f766e;
  --callout-background: #f0fdfa;
  --callout-border-dark: #2dd4bf;
  --callout-background-dark: #042f2e;
  margin-block: 1rem;
  padding: 0.65rem 1rem;
  border-inline-start: 3px solid var(--callout-border);
  border-radius: 0.35rem;
  background: var(--callout-background);
}

[data-theme="dark"] .document-editor .milkdown [data-callout] {
  border-inline-start-color: var(--callout-border-dark);
  background: var(--callout-background-dark);
}

.document-editor .milkdown [data-callout="info"] {
  --callout-border: #2563eb;
  --callout-background: #eff6ff;
  --callout-border-dark: #60a5fa;
  --callout-background-dark: #172554;
}

.document-editor .milkdown [data-callout="warning"] {
  --callout-border: #b45309;
  --callout-background: #fffbeb;
  --callout-border-dark: #fbbf24;
  --callout-background-dark: #451a03;
}

.document-editor .milkdown [data-callout="alert"] {
  --callout-border: #b91c1c;
  --callout-background: #fef2f2;
  --callout-border-dark: #f87171;
  --callout-background-dark: #450a0a;
}

.document-editor .milkdown [data-callout="success"] {
  --callout-border: #15803d;
  --callout-background: #f0fdf4;
  --callout-border-dark: #4ade80;
  --callout-background-dark: #052e16;
}

.document-editor .milkdown .callout-controls:not([hidden]) {
  margin-block-end: 0.5rem;
}

.document-editor .milkdown .callout-controls select {
  appearance: auto;
  border: 1px solid var(--crepe-color-outline);
  border-radius: 0.3rem;
  background: var(--crepe-color-surface);
  padding: 0.15rem 0.4rem;
  font-size: 0.875rem;
}

.document-editor .milkdown [data-callout] > div:last-child > :first-child {
  margin-block-start: 0;
}

.document-editor .milkdown [data-callout] > div:last-child > :last-child {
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

<style scoped>
@reference "./style.css";

.page-edit-icon {
  @apply inline-flex size-10 shrink-0 items-center justify-center rounded-md border enabled:cursor-pointer enabled:hover:bg-slate-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#526852] disabled:cursor-not-allowed disabled:text-slate-500 dark:enabled:hover:bg-slate-800 dark:focus-visible:outline-[#aec1a5] dark:disabled:text-slate-400;
}

.page-save-button {
  @apply disabled:cursor-not-allowed disabled:border-slate-200 disabled:bg-slate-100 disabled:text-slate-500 dark:disabled:border-slate-700 dark:disabled:bg-slate-800 dark:disabled:text-slate-400;
}

.page-save-continue {
  @apply enabled:border-[#526852] enabled:bg-[#eaf0e6] enabled:text-[#354837] enabled:hover:bg-[#dce7d7] dark:enabled:border-[#aec1a5] dark:enabled:bg-[#293b2e] dark:enabled:text-[#dce7d7] dark:enabled:hover:bg-[#354837];
}

.page-save-publish {
  @apply enabled:border-[#526852] enabled:bg-[#526852] enabled:text-white enabled:hover:border-[#435743] enabled:hover:bg-[#435743] dark:enabled:border-[#aec1a5] dark:enabled:bg-[#aec1a5] dark:enabled:text-[#253428] dark:enabled:hover:border-[#c1d1b9] dark:enabled:hover:bg-[#c1d1b9];
}

.page-action-option {
  @apply flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left font-medium hover:bg-slate-100 disabled:opacity-60 dark:hover:bg-slate-800;
}

.page-action-icon {
  @apply inline-flex size-10 shrink-0 items-center justify-center rounded-lg text-slate-600 hover:bg-slate-100 disabled:opacity-60 dark:text-slate-300 dark:hover:bg-slate-800;
}
</style>
