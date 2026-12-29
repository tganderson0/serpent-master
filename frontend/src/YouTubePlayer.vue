<script setup lang="ts">
import { ref, watch } from 'vue'
import { videoId } from './youtube'

const props = defineProps<{ id: string, editing: boolean }>()
const emit = defineEmits<{ change: [id: string] }>()
const input = ref('')
const invalid = ref(false)
const changing = ref(false)

function reset() {
  input.value = ''
  invalid.value = changing.value = false
}
watch(() => [props.id, props.editing], reset)

function embed() {
  const id = videoId(input.value)
  if (!id) {
    invalid.value = true
    return
  }
  emit('change', id)
  reset()
}
</script>

<template>
  <section class="my-4 space-y-2" aria-label="YouTube video">
    <template v-if="id">
      <iframe class="block aspect-video min-h-[200px] w-full rounded-lg bg-black"
        :src="'https://www.youtube.com/embed/' + id" title="YouTube video player"
        loading="lazy" referrerpolicy="strict-origin-when-cross-origin"
        allow="encrypted-media; picture-in-picture; fullscreen" allowfullscreen />
      <div v-if="editing && !changing" class="text-right text-sm">
        <button type="button" @click="changing = true">Change video</button>
      </div>
    </template>
    <div v-else-if="!editing">No YouTube video selected</div>
    <form v-if="editing && (!id || changing)" class="flex flex-wrap items-center gap-3" @submit.prevent="embed">
      <input v-model="input" class="min-w-0 flex-1 basis-48 rounded-md border px-3 py-2"
        aria-label="YouTube video URL" placeholder="Paste a YouTube video URL" @input="invalid = false">
      <button type="submit" class="rounded-md bg-red-700 px-3 py-2 text-white">Embed</button>
      <button v-if="id" type="button" @click="reset">Cancel</button>
      <span v-if="invalid" role="alert" class="w-full text-sm">Enter a YouTube video link or 11-character video ID.</span>
    </form>
  </section>
</template>
