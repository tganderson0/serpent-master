<script setup lang="ts">
import ReferenceText from './ReferenceText.vue'
import FormattedReference from './FormattedReference.vue'
import { computed, onUnmounted, ref, watch } from 'vue'
import MonsterCard from './MonsterCard.vue'
import { beyondUrl, localArtwork, readPreview, type BeyondPreview } from './dndbeyond'

const props = defineProps<{ url: string, editing: boolean, snapshot: BeyondPreview | null }>()
const emit = defineEmits<{ change: [url: string, snapshot?: BeyondPreview] }>()
const input = ref(props.url)
const invalid = ref(false)
const changing = ref(false)
const title = computed(() => {
  const parts = new URL(props.url).pathname.split('/').filter(Boolean)
  return parts.map(part => part.replace(/^\d+-/, '').replaceAll('-', ' ')).join(' / ') || 'Home'
})

function reset() {
  input.value = props.url
  invalid.value = changing.value = false
}
watch(() => [props.url, props.editing], reset)

function save() {
  const url = beyondUrl(input.value)
  if (!url) {
    invalid.value = true
    return
  }
  if (url !== props.url) emit('change', url)
  reset()
}

const temporary = ref<BeyondPreview>()
const preview = computed(() => props.snapshot ?? temporary.value)
let capture = false
const isClass = computed(() => props.url && new URL(props.url).pathname.startsWith('/classes/'))
const monster = computed(() => props.url && new URL(props.url).pathname.startsWith('/monsters/') && preview.value)
let generation = 0
const loading = ref(false)
const artworkWarning = ref('')
const error = ref('')
let timer: number | undefined

function stopLoading() {
  generation++
  window.clearTimeout(timer)
  loading.value = false
}
onUnmounted(stopLoading)
watch(() => [props.url, props.snapshot, props.editing], () => {
  stopLoading()
  if (!props.snapshot) artworkWarning.value = ''
  temporary.value = undefined
  capture = false
  error.value = ''
})

function requestPreview() {
  if (!loading.value) error.value = 'Enable Serpentmaster References in Safari and allow access to this site.'
}

async function storeCard(card: BeyondPreview) {
  const current = generation
  if (localArtwork(card.image) && !card.image.startsWith('data:image/webp;')) {
    loading.value = true
    try {
      const { compressArtwork } = await import('./webp')
      const image = await compressArtwork(card.image)
      if (current !== generation) return
      card = { ...card, image }
    } catch {
      if (current !== generation) return
      artworkWarning.value = 'WebP conversion failed. Kept the original image.'
    } finally {
      if (current === generation) loading.value = false
    }
  }
  if (props.editing) emit('change', props.url, card)
}

function receivePreview(event: Event) {
  try {
    const result = JSON.parse((event as CustomEvent).detail)
    stopLoading()
    error.value = ''
    if (result.pending) {
      capture = props.editing
      loading.value = true
      timer = window.setTimeout(() => {
        stopLoading()
        error.value = 'Preview timed out. Check the D&D Beyond tab and try again.'
      }, 20000)
    } else if (typeof result.error === 'string') {
      error.value = result.error
    } else {
      const card = readPreview(result)
      if (!card) error.value = 'Invalid reference response.'
      else {
        artworkWarning.value = ''
        if (result.artworkFailed || (card.image && !localArtwork(card.image))) {
          artworkWarning.value = 'Artwork could not be copied. Check the Safari extension and refresh to retry.'
          delete card.image
        }
        if (capture && props.editing) {
          if (!card.image && localArtwork(props.snapshot?.image)) {
            emit('change', props.url, { ...card, image: props.snapshot.image })
          } else void storeCard(card)
        } else temporary.value = card
      }
    }
  } catch {
    stopLoading()
    error.value = 'Check the Safari extension configuration and reload this page.'
  }
}
</script>

<template>
  <section class="beyond" :class="{ loaded: monster && !changing }">
    <MonsterCard v-if="monster && !changing" :card="monster" :url="url" />
    <div v-if="!monster || changing" class="text-xs font-bold uppercase tracking-wider">D&amp;D Beyond</div>
    <div v-if="url && !changing && (!monster || editing || !snapshot)" class="flex flex-wrap items-center gap-3">
      <a v-if="!monster" class="min-w-0 flex-auto break-all underline" :class="{ capitalize: !preview }" :href="url" target="_blank" rel="noopener noreferrer"
        :data-tooltip="url">{{ preview?.title || title }} ↗</a>
      <button v-if="editing || !snapshot" type="button" class="beyond-primary"
        :key="url + editing" :data-beyond-preview="url" :disabled="loading"
        @click="requestPreview" @beyond-result="receivePreview">
        {{ loading ? 'Loading…' : preview ? 'Refresh' : 'Show inline' }}
      </button>
      <button v-if="editing" type="button" class="text-sm" @click="changing = true">Change link</button>
    </div>
    <form v-else-if="editing" class="flex flex-wrap items-center gap-3" @submit.prevent="save">
      <input v-model="input" class="min-w-0 flex-1 basis-48 rounded-md border px-3 py-2"
        aria-label="D&D Beyond URL" placeholder="Paste a D&D Beyond URL" @input="invalid = false">
      <button type="submit" class="beyond-primary">{{ url ? 'Update link' : 'Add link' }}</button>
      <button v-if="url" type="button" @click="reset">Cancel</button>
      <span v-if="invalid" role="alert" class="w-full text-sm">Enter an HTTPS link to www.dndbeyond.com.</span>
    </form>
    <div v-else-if="!url">No D&amp;D Beyond link selected</div>
    <p v-if="artworkWarning" role="status" class="text-sm">{{ artworkWarning }}</p>
    <p v-else-if="editing && snapshot?.image && !localArtwork(snapshot.image)" class="text-sm">
      Refresh and save the page to copy this artwork locally.
    </p>
    <p v-if="error && !changing" class="text-sm" role="alert">{{ error }}</p>
    <div v-if="preview && !monster && !changing" class="min-w-0 border-t border-current/20 pt-3 text-sm"
      :class="{ 'max-h-[36rem] overflow-auto': !preview.blocks }">
      <img v-if="localArtwork(preview.image)" :src="preview.image" :alt="preview.title"
        class="mx-auto max-h-72 object-contain">
      <dl v-if="preview.fields.length" class="mb-4 grid grid-cols-[repeat(auto-fit,minmax(9rem,1fr))] gap-3">
        <div v-for="(field, index) in preview.fields" :key="field.label">
          <dt class="text-xs font-bold uppercase tracking-wide opacity-75">{{ field.label }}</dt>
          <dd><ReferenceText :text="field.value" :links="preview.links" :section="'field' + index" /></dd>
        </div>
      </dl>
      <FormattedReference v-if="preview.blocks" :card="preview" :collapsible="Boolean(isClass)" />
      <div v-else class="whitespace-pre-wrap break-words leading-relaxed"><ReferenceText :text="preview.body" :links="preview.links" /></div>
    </div>
  </section>
</template>

<style scoped>
.milkdown .beyond {
  margin: 1rem 0;
  padding: 1rem;
  border: 1px solid #8886;
  border-radius: 8px;
  white-space: normal;
}
.milkdown .beyond.loaded { padding: 0; border: 0; }
.milkdown .beyond button {
  padding: 4px 10px;
  font-size: 13px;
  border-radius: 5px;
  border: 1px solid #8887;
  cursor: pointer;
}
.milkdown .beyond button:hover { background: #8883; }
.milkdown .beyond button.beyond-primary {
  background: var(--crepe-color-inverse);
  color: var(--crepe-color-on-inverse);
}
.milkdown .beyond button.beyond-primary:hover:not(:disabled) {
  background: color-mix(in srgb, var(--crepe-color-inverse) 85%, var(--crepe-color-on-inverse));
}
.milkdown .beyond button.beyond-primary:disabled {
  opacity: 0.6;
  cursor: default;
}
.milkdown .beyond.loaded > .flex { justify-content: flex-end; margin-top: 8px; }
</style>
