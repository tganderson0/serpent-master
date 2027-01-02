<script setup lang="ts">
import ThemeToggle from './ThemeToggle.vue'

defineProps<{ topic: 'markdown' | 'shortcuts' }>()

const markdownExamples = [
  ['Heading', '## Section heading'],
  ['Bold', '**bold text**'],
  ['Italic', '*italic text*'],
  ['Strikethrough', '~~crossed out~~'],
  ['Link', '[Link text](https://example.com)'],
  ['Image', '![Alt text](https://example.com/image.png)'],
  ['Bulleted list', '- First item\n- Second item'],
  ['Numbered list', '1. First item\n2. Second item'],
  ['Task list', '- [ ] To do\n- [x] Done'],
  ['Block quote', '> Quoted text'],
  ['Inline code', '`code`'],
  ['Code block', '```js\nconsole.log("Hello")\n```'],
  ['Table', '| Name | Status |\n| --- | --- |\n| Draft | Ready |'],
]

const workspaceShortcuts = [
  ['Search page titles and folder names', 'Mod + K'],
  ['Move through search results', '↑ / ↓'],
  ['Open the selected search result', 'Enter'],
  ['Close search', 'Esc'],
]

const editingShortcuts = [
  ['Save and continue editing', 'Mod + S'],
  ['Return to View mode, saving any pending edits', 'Mod + Shift + S'],
  ['Bold', 'Mod + B'],
  ['Italic', 'Mod + I'],
  ['Inline code', 'Mod + E'],
  ['Block quote', 'Mod + Shift + B'],
  ['Undo', 'Mod + Z'],
  ['Redo', 'Mod + Shift + Z or Mod + Y'],
]

const shortcutSections = [
  { title: 'Workspace context menus', shortcuts: [
    ['Open actions for the focused workspace item', 'Shift + F10 or Context Menu'],
    ['Move between actions', 'Up / Down or Home / End'],
    ['Run the focused action', 'Enter or Space'],
    ['Close the context menu', 'Esc'],
  ] },
  { title: 'Workspace search', shortcuts: workspaceShortcuts },
  { title: 'Viewing a page', shortcuts: [
    ['Edit page', 'Mod + E'],
  ] },
  { title: 'Editing a page', shortcuts: editingShortcuts },
]
</script>

<template>
  <main class="mx-auto max-w-3xl px-4 py-8 sm:px-8 sm:py-12">
    <header class="mb-6 flex items-center justify-between gap-4">
      <RouterLink :to="{ name: 'workspace' }" class="text-sm font-medium underline underline-offset-4">
        Back to workspace
      </RouterLink>
      <ThemeToggle />
    </header>

    <nav aria-label="Editor help" class="mb-8 flex flex-wrap gap-x-5 gap-y-2 border-b border-slate-200 pb-3 dark:border-slate-700">
      <RouterLink :to="{ name: 'markdown-help' }" class="hover:underline" exact-active-class="font-semibold underline underline-offset-4">
        Markdown
      </RouterLink>
      <RouterLink :to="{ name: 'keyboard-shortcuts-help' }" class="hover:underline" exact-active-class="font-semibold underline underline-offset-4">
        Keyboard shortcuts
      </RouterLink>
    </nav>

    <template v-if="topic === 'markdown'">
      <h1 class="text-3xl font-semibold">Markdown help</h1>
      <p class="mt-3">
        Use the pencil button to enter Edit mode. For a heading or list, start on a new line and type the marker followed by a space.
        For blocks such as tables and callouts, type <kbd>/</kbd> in an empty paragraph to open the block menu. In the iOS source editor, type <kbd>/</kbd> at the start of a line to insert a special-block directive.
      </p>

      <dl class="mt-6 divide-y divide-slate-200 border-y border-slate-200 dark:divide-slate-700 dark:border-slate-700">
        <div v-for="[label, example] in markdownExamples" :key="label"
          class="grid gap-2 py-3 sm:grid-cols-[10rem_minmax(0,1fr)]">
          <dt class="font-medium">{{ label }}</dt>
          <dd class="min-w-0">
            <pre class="overflow-x-auto rounded-md bg-slate-100 px-3 py-2 text-sm dark:bg-slate-800"><code>{{ example }}</code></pre>
          </dd>
        </div>
      </dl>

      <h2 class="mt-8 text-xl font-semibold">Code highlighting</h2>
      <p class="mt-2">
        In Edit mode, click the language button at the top of a code block and search for a language.
        Choose Text to turn off highlighting. The language is saved with the page and included in downloaded Markdown.
      </p>

      <h2 class="mt-8 text-xl font-semibold">Callouts</h2>
      <p class="mt-2">Choose Callout, Info, Warning, Alert, or Success from the block menu. In Edit mode, use the dropdown at the top of an existing callout to change its type. In Markdown, use <code>:::callout</code>, <code>:::info</code>, <code>:::warning</code>, <code>:::alert</code>, or <code>:::success</code> to open the block and <code>:::</code> to close it.</p>
      <pre class="mt-3 overflow-x-auto rounded-md bg-slate-100 px-3 py-2 text-sm dark:bg-slate-800"><code>{{ ':::callout\nRemember to save your changes.\n:::' }}</code></pre>
    </template>

    <template v-else>
      <h1 class="text-3xl font-semibold">Keyboard shortcuts</h1>
      <p class="mt-3">Use <kbd>Command</kbd> for <kbd>Mod</kbd> on macOS and <kbd>Ctrl</kbd> on Windows or Linux.</p>

      <section v-for="{ title, shortcuts } in shortcutSections" :key="title" class="mt-8">
        <h2 class="text-xl font-semibold">{{ title }}</h2>
        <dl class="mt-3 divide-y divide-slate-200 border-y border-slate-200 dark:divide-slate-700 dark:border-slate-700">
          <div v-for="[action, keys] in shortcuts" :key="action" class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3">
            <dt>{{ action }}</dt>
            <dd><kbd class="rounded bg-slate-100 px-2 py-1 text-sm dark:bg-slate-800">{{ keys }}</kbd></dd>
          </div>
        </dl>
      </section>
    </template>
  </main>
</template>
