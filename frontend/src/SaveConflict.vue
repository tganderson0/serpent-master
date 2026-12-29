<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { MergePart } from './pageMerge'

type MetadataConflict = { label: string; yours: string; latest: string; yourLabel: string; latestLabel: string }
const props = defineProps<{
  parts: MergePart[]
  metadata: MetadataConflict[]
  busy: boolean
  error: string
}>()
const emit = defineEmits<{ resolve: [markdown: string, values: string[]]; cancel: [] }>()
const dialog = ref<HTMLDialogElement>()
const resolutions = ref<Record<number, string>>({})
const metadataChoices = ref<Record<number, 'yours' | 'latest'>>({})
const resolved = computed(() =>
  props.parts.every((part, index) => 'text' in part || index in resolutions.value) &&
  props.metadata.every((_, index) => index in metadataChoices.value),
)

onMounted(() => dialog.value?.showModal())

function keepBoth(index: number, part: Extract<MergePart, { base: string }>) {
  const separator = part.yours && part.latest && !part.yours.endsWith('\n') ? '\n' : ''
  resolutions.value[index] = part.yours + separator + part.latest
}

function submit() {
  if (!resolved.value || props.busy) return
  emit('resolve',
    props.parts.map((part, index) => 'text' in part ? part.text : resolutions.value[index]!).join(''),
    props.metadata.map((item, index) => item[metadataChoices.value[index]!]),
  )
}

const button = 'rounded-md border border-slate-300 px-3 py-1.5 hover:bg-slate-100 disabled:opacity-50 dark:border-slate-600 dark:hover:bg-slate-800'
</script>

<template>
  <dialog ref="dialog" aria-labelledby="save-conflict-title" @cancel.prevent="!busy && emit('cancel')"
    class="m-auto max-h-[90dvh] w-[calc(100%-2rem)] max-w-4xl rounded-xl border border-slate-200 bg-white p-5 text-slate-900 shadow-xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
    <form class="space-y-4" @submit.prevent="submit">
      <div>
        <h2 id="save-conflict-title" class="text-lg font-semibold">Resolve save conflicts</h2>
        <p class="text-sm text-slate-600 dark:text-slate-400">Another save changed the same part of this page. Resolve each conflict to save the merged page.</p>
      </div>
      <fieldset v-for="(item, index) in metadata" :key="item.label" :disabled="busy" class="space-y-2">
        <legend class="font-medium">{{ item.label }}</legend>
        <label class="block"><input v-model="metadataChoices[index]" type="radio" :name="item.label" value="yours"> Yours · {{ item.yourLabel }}</label>
        <label class="block"><input v-model="metadataChoices[index]" type="radio" :name="item.label" value="latest"> Latest · {{ item.latestLabel }}</label>
      </fieldset>
      <template v-for="(part, index) in parts" :key="index">
        <fieldset v-if="'base' in part" :disabled="busy" class="space-y-2 rounded-lg border border-slate-200 p-3 dark:border-slate-700">
          <legend class="px-1 font-medium">Markdown conflict</legend>
          <details class="text-sm">
            <summary>Original</summary>
            <pre class="max-h-40 overflow-auto whitespace-pre-wrap p-2">{{ part.base || '(empty)' }}</pre>
          </details>
          <div class="grid gap-2 sm:grid-cols-2">
            <div v-for="side in (['yours', 'latest'] as const)" :key="side" class="min-w-0 rounded-md bg-slate-50 p-2 dark:bg-slate-800">
              <h3 class="text-sm font-medium">{{ side === 'yours' ? 'Your changes' : 'Latest saved' }}</h3>
              <pre class="my-2 max-h-48 overflow-auto whitespace-pre-wrap text-sm">{{ part[side] || '(empty)' }}</pre>
              <button type="button" :class="button" @click="resolutions[index] = part[side]">
                {{ side === 'yours' ? 'Use yours' : 'Use latest' }}
              </button>
            </div>
          </div>
          <button type="button" :class="button" @click="keepBoth(index, part)">Keep both</button>
          <label class="block text-sm">
            Resolved Markdown
            <textarea :value="resolutions[index]" rows="4" spellcheck="false"
              class="mt-1 block w-full rounded-md border border-slate-300 p-2 font-mono dark:border-slate-600 dark:bg-slate-950"
              @input="resolutions[index] = ($event.target as HTMLTextAreaElement).value"></textarea>
          </label>
        </fieldset>
      </template>
      <p v-if="error" role="alert" class="text-red-800 dark:text-red-300">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <button type="button" :class="button" :disabled="busy" @click="emit('cancel')">Keep editing</button>
        <button type="submit" :class="button" :disabled="busy || !resolved">{{ busy ? 'Saving…' : 'Save merged page' }}</button>
      </div>
    </form>
  </dialog>
</template>
