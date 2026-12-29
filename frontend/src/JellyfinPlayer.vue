<script setup lang="ts">
import { computed, nextTick, onScopeDispose, ref, watch } from 'vue'
import { findJellyfinMedia, getPlaylistSongs, jellyfinAudioURL, type JellyfinMedia } from './jellyfinApi'
import JellyfinCover from './JellyfinCover.vue'
import type { JellyfinSelection } from './jellyfinBlock'

const props = defineProps<{ selection: JellyfinSelection; editing: boolean }>()
const emit = defineEmits<{ change: [selection: JellyfinSelection] }>()
const audio = ref<HTMLAudioElement>()
const playing = ref(false)
const playLabel = computed(() => playing.value ? 'Pause' : 'Play')

const elapsed = ref(0)
const duration = ref(0)
const volume = ref(1)

function clock(seconds: number) {
  return Math.floor(seconds / 60) + ':' + String(Math.floor(seconds % 60)).padStart(2, '0')
}

function syncTime() {
  const player = audio.value
  if (!player) return
  elapsed.value = player.currentTime
  duration.value = Number.isFinite(player.duration) ? player.duration : 0
}

function seek(event: Event) {
  if (!audio.value || !duration.value) return
  audio.value.currentTime = (event.target as HTMLInputElement).valueAsNumber
  syncTime()
}

function changeVolume(event: Event) {
  if (!audio.value) return
  volume.value = (event.target as HTMLInputElement).valueAsNumber
  audio.value.muted = false
  audio.value.volume = volume.value
}

function syncVolume() {
  if (audio.value) volume.value = audio.value.muted ? 0 : audio.value.volume
}

function syncPlayback() {
  const player = audio.value
  playing.value = !!player && !player.paused && !player.ended && !player.error
}

async function togglePlayback() {
  const player = audio.value
  if (!player) return
  if (!player.paused && !player.ended) {
    player.pause()
    return
  }
  try {
    await player.play()
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') return
    if (audio.value === player && !playbackError.value) playbackError.value = 'Could not resume playback.'
  }
}
type RepeatMode = 'off' | 'all' | 'one'

function savedRepeatMode({ kind, repeat, repeatOne }: JellyfinSelection): RepeatMode {
  if (repeatOne || (kind === 'song' && repeat)) return 'one'
  return repeat ? 'all' : 'off'
}

const repeatMode = ref(savedRepeatMode(props.selection))
const shuffle = ref(props.selection.shuffle)
const changing = ref(false)
const searchInput = ref<HTMLInputElement>()
const pickerTrigger = ref<HTMLButtonElement>()
const search = ref('')
const results = ref<JellyfinMedia[]>([])
const searchOffset = ref<number | null>(null)
const searched = ref(false)
const searchBusy = ref(false)
const searchError = ref('')
let searchRequest: AbortController | undefined
let searchTimer: number | undefined
let activeSearch = ''

const songs = ref<JellyfinMedia[]>([])
const playlistOpen = ref(false)
const playlistTrigger = ref<HTMLButtonElement>()
let playlistListLoad: Promise<void> | undefined
const queueOffset = ref<number | null>(0)
const position = ref(-1)
const shuffleOrder = ref<number[]>([])
const queueBusy = ref(false)
const queueError = ref('')
const playbackError = ref('')
let queueRequest: AbortController | undefined

const isPlaylist = computed(() => props.selection.kind === 'playlist')
const repeatLabel = computed(() => {
  const mode = repeatMode.value
  if (mode === 'off') return 'Repeat off'
  if (mode === 'all') return 'Repeat playlist'
  return isPlaylist.value ? 'Repeat one song' : 'Repeat song'
})
const song = computed(() => isPlaylist.value ? songs.value[position.value] : undefined)
const playID = computed(() => isPlaylist.value ? song.value?.id : props.selection.id)
const shufflePosition = computed(() => shuffleOrder.value.indexOf(position.value))
const canGoBack = computed(() => shuffle.value ? shufflePosition.value > 0 : position.value > 0)
const canAdvance = computed(() => {
  if (queueOffset.value !== null || (repeatMode.value === 'all' && songs.value.length > 1)) return true
  if (!shuffle.value) return position.value + 1 < songs.value.length
  return shuffleOrder.value.length
    ? shufflePosition.value + 1 < shuffleOrder.value.length
    : songs.value.length > 1
})

watch(() => savedRepeatMode(props.selection), (mode) => { repeatMode.value = mode })
watch(() => props.selection.shuffle, (value) => { shuffle.value = value })
watch(shuffle, () => { shuffleOrder.value = [] })

watch(() => [props.selection.id, props.selection.kind], () => {
  queueRequest?.abort()
  playlistListLoad = undefined
  playlistOpen.value = false
  songs.value = []
  queueOffset.value = 0
  queueBusy.value = false
  position.value = -1
  shuffleOrder.value = []
  queueError.value = ''
  playbackError.value = ''
})

watch(playID, () => {
  elapsed.value = duration.value = 0
  playing.value = false
  playbackError.value = ''
})

watch(() => props.editing, (editing) => {
  if (!editing) closeSearch(false)
})

watch(search, () => {
  if (!changing.value || search.value.trim() === activeSearch) return
  window.clearTimeout(searchTimer)
  searchRequest?.abort()
  results.value = []
  searchOffset.value = null
  searched.value = false
  searchError.value = ''
  searchBusy.value = true
  searchTimer = window.setTimeout(() => { void find() }, 250)
})

onScopeDispose(() => {
  window.clearTimeout(searchTimer)
  searchRequest?.abort()
  queueRequest?.abort()
  audio.value?.pause()
})

function closeSearch(restoreFocus = true) {
  window.clearTimeout(searchTimer)
  searchRequest?.abort()
  changing.value = false
  searchBusy.value = false
  if (restoreFocus) void nextTick(() => pickerTrigger.value?.focus())
}

function repeatAttributes(kind: JellyfinSelection['kind']) {
  return {
    repeat: repeatMode.value === 'all' || (kind === 'song' && repeatMode.value === 'one'),
    repeatOne: kind === 'playlist' && repeatMode.value === 'one',
  }
}

function cycleRepeat() {
  if (repeatMode.value === 'off') {
    repeatMode.value = isPlaylist.value ? 'all' : 'one'
  } else {
    repeatMode.value = repeatMode.value === 'all' ? 'one' : 'off'
  }
  if (props.editing) emit('change', { ...props.selection, ...repeatAttributes(props.selection.kind) })
}

function toggleShuffle() {
  shuffle.value = !shuffle.value
  if (props.editing) emit('change', { ...props.selection, shuffle: shuffle.value })
}

function mediaLabel(item: JellyfinMedia) {
  return item.artist ? `${item.name} — ${item.artist}` : item.name
}

function choose(item: JellyfinMedia) {
  emit('change', {
    id: item.id, kind: item.kind, label: mediaLabel(item), ...repeatAttributes(item.kind),
    shuffle: item.kind === 'playlist' && shuffle.value,
  })
  closeSearch()
}

async function find(offset = 0) {
  window.clearTimeout(searchTimer)
  searchRequest?.abort()
  const request = new AbortController()
  searchRequest = request
  searchBusy.value = true
  searchError.value = ''
  searched.value = false
  if (!offset) {
    activeSearch = search.value.trim()
    results.value = []
    searchOffset.value = null
  }
  try {
    const data = await findJellyfinMedia(activeSearch, offset, request.signal)
    if (request.signal.aborted) return
    const tracks = data.tracks ?? []
    results.value = offset ? [...results.value, ...tracks] : tracks
    searchOffset.value = data.next_offset
    searched.value = true
  } catch (cause) {
    if (!request.signal.aborted) searchError.value = cause instanceof Error ? cause.message : 'Could not load Jellyfin media.'
  } finally {
    if (!request.signal.aborted) searchBusy.value = false
  }
}

function openSearch() {
  changing.value = true
  void find()
  void nextTick(() => searchInput.value?.focus())
}

async function loadSongs(through: number | null) {
  if (queueOffset.value === null || (through !== null && through < songs.value.length)) return
  const request = new AbortController()
  queueRequest = request
  queueBusy.value = true
  queueError.value = ''
  try {
    while (queueOffset.value !== null && (through === null || through >= songs.value.length)) {
      const offset: number = queueOffset.value
      const page = await getPlaylistSongs(props.selection.id, offset, request.signal)
      if (request.signal.aborted) return
      songs.value.push(...(page.tracks ?? []))
      queueOffset.value = page.next_offset
    }
  } catch (cause) {
    if (!request.signal.aborted) queueError.value = cause instanceof Error ? cause.message : 'Could not load the playlist.'
  } finally {
    if (!request.signal.aborted) queueBusy.value = false
  }
}

function loadPlaylistList() {
  const pending = loadSongs(null)
  playlistListLoad = pending
  void pending.then(() => {
    if (playlistListLoad === pending) playlistListLoad = undefined
  })
}

function closePlaylistList() {
  playlistOpen.value = false
  void nextTick(() => playlistTrigger.value?.focus())
}

function togglePlaylistList() {
  if (playlistOpen.value) {
    closePlaylistList()
  } else {
    playlistOpen.value = true
    loadPlaylistList()
  }
}

function choosePlaylistSong(index: number) {
  closePlaylistList()
  void playPlaylistSong(index)
}

async function onPlaylistEnded() {
  if (!isPlaylist.value || repeatMode.value === 'one') return
  const endedSong = song.value
  await playlistListLoad
  if (endedSong && song.value === endedSong && !audio.value?.loop) {
    void movePlaylist(1)
  }
}

function shuffledIndices(avoidFirst: number, exclude?: number) {
  const order = songs.value.map((_, index) => index).filter((index) => index !== exclude)
  for (let index = order.length - 1; index > 0; index--) {
    const other = Math.floor(Math.random() * (index + 1))
    const item = order[index]!
    order[index] = order[other]!
    order[other] = item
  }
  if (order.length > 1 && order[0] === avoidFirst) {
    const other = 1 + Math.floor(Math.random() * (order.length - 1))
    order[0] = order[other]!
    order[other] = avoidFirst
  }
  return order
}

function nextShuffledIndex(direction: -1 | 1, started: boolean) {
  if (!shuffleOrder.value.length) {
    // Keep the current track in place when shuffle is enabled during playback.
    shuffleOrder.value = started
      ? [position.value, ...shuffledIndices(position.value + 1, position.value)]
      : shuffledIndices(0)
  }
  const next = started ? shufflePosition.value + direction : 0
  if (next < shuffleOrder.value.length) return shuffleOrder.value[next]
  if (repeatMode.value !== 'all') return undefined

  const order = shuffledIndices(position.value)
  shuffleOrder.value = order
  return order[0]
}

async function movePlaylist(direction: -1 | 1) {
  if (queueBusy.value || (direction < 0 && !canGoBack.value)) return
  const playlist = props.selection.id
  const started = Boolean(song.value)
  const orderedIndex = started ? position.value + direction : 0
  queueError.value = ''
  await loadSongs(shuffle.value ? null : orderedIndex)
  if (props.selection.id !== playlist || queueRequest?.signal.aborted || queueError.value || !songs.value.length) return

  const index = shuffle.value ? nextShuffledIndex(direction, started) : orderedIndex
  if (index === undefined || (index >= songs.value.length && repeatMode.value !== 'all')) return
  await playPlaylistSong(index < songs.value.length ? index : 0)
}

async function playPlaylistSong(index: number) {
  const playlist = props.selection.id
  position.value = index
  playbackError.value = ''
  await nextTick()
  if (props.selection.id !== playlist || position.value !== index) return
  const player = audio.value
  if (player) {
    player.currentTime = 0
    await player.play().catch((error) => {
      if (error instanceof DOMException && error.name === 'AbortError') return
      if (props.selection.id === playlist && position.value === index && !playbackError.value) {
        playbackError.value = 'Press Play to continue.'
      }
    })
  }
}
</script>

<template>
  <section class="jellyfin-player"
    aria-label="Jellyfin player">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex min-w-0 flex-1 items-center gap-3">
        <JellyfinCover v-if="selection.id" :id="selection.id" :kind="selection.kind" class="size-14" />
        <div class="min-w-0">
          <div class="text-xs font-medium text-slate-600 dark:text-slate-300">Jellyfin{{ isPlaylist ? ' playlist' : '' }}</div>
          <div class="line-clamp-2 font-semibold" :data-tooltip="selection.label">{{ selection.label || (selection.id ? 'Jellyfin track' : 'Choose a song or playlist') }}</div>
        </div>
      </div>
    </div>

    <div v-if="selection.id" class="grid min-w-0 grid-cols-1 gap-2">
      <div v-if="song" class="line-clamp-2 text-center" :data-tooltip="mediaLabel(song)" aria-live="polite">{{ mediaLabel(song) }}</div>
      <div class="flex flex-wrap items-center justify-center gap-1 sm:gap-2" role="group" aria-label="Playback controls">
        <button v-if="isPlaylist" type="button" class="playback-toggle" data-tooltip="Shuffle playlist"
          aria-label="Shuffle playlist" :aria-pressed="shuffle" :disabled="queueBusy" @click="toggleShuffle">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="M3 6h3c4 0 6 12 10 12h5m-3-3 3 3-3 3M3 18h3c1.5 0 2.7-1.7 3.8-4m4.4-4c1.1-2.3 2.3-4 3.8-4h3m-3-3 3 3-3 3" />
          </svg>
        </button>
        <button v-if="playID && song" type="button" class="playback-toggle" data-tooltip="Previous track" aria-label="Previous track"
          :disabled="!canGoBack || queueBusy" @click="movePlaylist(-1)">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="M5 5v14M19 5 9 12l10 7Z" />
          </svg>
        </button>
        <button v-if="playID || songs.length || queueOffset !== null" type="button" class="playback-toggle"
          :data-tooltip="playLabel" :aria-label="playLabel" :disabled="!playID && queueBusy"
          @click="playID ? togglePlayback() : movePlaylist(1)">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" class="size-5">
            <path v-if="playID && playing" d="M5 4h5v16H5zM14 4h5v16h-5z" />
            <path v-else d="M6 3v18l15-9z" />
          </svg>
        </button>
        <span v-else>This playlist has no songs.</span>
        <button v-if="playID && song" type="button" class="playback-toggle" data-tooltip="Next track" aria-label="Next track"
          :disabled="!canAdvance || queueBusy" @click="movePlaylist(1)">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="M19 5v14M5 5l10 7-10 7Z" />
          </svg>
        </button>
        <button type="button" class="playback-toggle" :data-tooltip="repeatLabel" :aria-label="repeatLabel"
          :data-active="repeatMode !== 'off'" @click="cycleRepeat">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
            stroke-linecap="round" stroke-linejoin="round" class="size-5">
            <path d="m17 2 4 4-4 4M21 6H7a4 4 0 0 0-4 4v1m4 11-4-4 4-4m-4 4h14a4 4 0 0 0 4-4v-1" />
            <path v-if="repeatMode === 'one'" d="m11 11 1.5-1v4" />
          </svg>
        </button>
      </div>
      <div v-if="playID" class="flex flex-wrap items-center gap-x-5 gap-y-1 text-xs tabular-nums">
        <div class="flex min-w-0 flex-1 basis-48 items-center gap-2">
          <span>{{ clock(elapsed) }}</span>
          <input type="range" aria-label="Seek" min="0" :max="duration" step="0.1" :value="elapsed"
            :aria-valuetext="clock(elapsed) + ' of ' + clock(duration)" :disabled="!duration"
            class="min-w-0 flex-1" @input="seek">
          <span>{{ duration ? clock(duration) : '–:––' }}</span>
        </div>
        <label class="flex items-center gap-2">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"
            stroke-linecap="round" stroke-linejoin="round" class="size-4">
            <path d="M3 9h4l5-4v14l-5-4H3z" />
            <path v-if="volume > 0" d="M16 8a6 6 0 0 1 0 8" />
            <path v-if="volume > 0.5" d="M19 5a10 10 0 0 1 0 14" />
            <path v-if="!volume" d="m16 10 5 5m0-5-5 5" />
          </svg>
          <input type="range" aria-label="Volume" min="0" max="1" step="0.01" :value="volume"
            :aria-valuetext="Math.round(volume * 100) + '%'" class="w-24" @input="changeVolume">
        </label>
      </div>
    </div>

    <div v-if="selection.id && isPlaylist" class="grid grid-cols-1 gap-2">
      <div v-if="queueBusy && !playlistOpen && (!playID || (song && shuffle))" role="status">
        {{ shuffle ? 'Preparing shuffle…' : 'Loading playlist…' }}
      </div>
      <div v-if="queueError && !playlistOpen" role="alert" class="text-red-800 dark:text-red-300">{{ queueError }}</div>

      <div @keydown.esc="playlistOpen && closePlaylistList()">
        <button ref="playlistTrigger" type="button" class="jellyfin-button playlist-disclosure"
          :aria-expanded="playlistOpen" :disabled="queueBusy && !playlistOpen" @click="togglePlaylistList">
          Playlist songs
          <svg aria-hidden="true" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"
            stroke-linecap="round" stroke-linejoin="round" class="size-4" :class="{ 'rotate-180': playlistOpen }">
            <path d="m4 6 4 4 4-4" />
          </svg>
        </button>
        <div v-if="playlistOpen" class="media-picker playlist-songs">
          <div v-if="songs.length" class="max-h-72 overflow-y-auto overscroll-contain" role="list" aria-label="Playlist songs">
            <div v-for="(track, index) in songs" :key="`${index}-${track.id}`" role="listitem">
              <button type="button" class="media-result playlist-song" :aria-current="index === position ? 'true' : undefined"
                :disabled="queueBusy" @click="choosePlaylistSong(index)">
                <span class="text-right text-xs tabular-nums text-slate-500 dark:text-slate-400">{{ index + 1 }}</span>
                <span class="min-w-0">
                  <span class="block break-words font-semibold">{{ track.name }}</span>
                  <span v-if="track.artist" class="block break-words text-xs text-slate-600 dark:text-slate-300">{{ track.artist }}</span>
                </span>
                <span v-if="index === position" class="media-kind">Current</span>
              </button>
            </div>
          </div>
          <div v-if="queueBusy" class="media-message" role="status">Loading playlist songs…</div>
          <div v-else-if="queueError" class="media-message text-red-800 dark:text-red-300" role="alert">
            {{ queueError }}
            <button type="button" class="media-quiet-button" @click="loadPlaylistList">Try again</button>
          </div>
          <div v-else-if="!songs.length" class="media-message">No songs to show.</div>
        </div>
      </div>
    </div>

    <audio v-if="playID" ref="audio" hidden preload="none" :volume="volume" :src="jellyfinAudioURL(playID)"
      :loop="repeatMode === 'one'" :aria-label="song ? mediaLabel(song) : selection.label || 'Jellyfin audio'"
      @play="syncPlayback" @pause="syncPlayback" @emptied="syncPlayback(); syncTime()"
      @durationchange="syncTime" @timeupdate="syncTime" @volumechange="syncVolume"
      @playing="playbackError = ''"
      @ended="syncPlayback(); onPlaylistEnded()"
      @error="syncPlayback(); playbackError = 'Could not play this song. Check your Jellyfin connection and the song’s audio format.'" />
    <div v-if="playbackError" role="status" class="text-slate-700 dark:text-slate-200">
      {{ playbackError }} <a href="/settings" class="underline">Settings</a>
    </div>

    <template v-if="editing">
      <button v-if="!changing" ref="pickerTrigger" type="button" class="jellyfin-button" @click="openSearch">
        {{ selection.id ? 'Change song or playlist' : 'Browse Jellyfin' }}
      </button>
      <div v-else class="media-picker" @keydown.esc.stop.prevent="closeSearch()">
        <div class="media-picker-header">
          <div class="font-semibold">Jellyfin library</div>
          <button type="button" class="media-quiet-button" @click="closeSearch()">Close</button>
        </div>
        <form class="media-picker-form" role="search" aria-label="Jellyfin library" @submit.prevent="find()">
          <label class="relative block">
            <span class="sr-only">Search songs and playlists</span>
            <span aria-hidden="true" class="media-search-icon" />
            <input ref="searchInput" v-model="search" type="search" maxlength="150" autocomplete="off"
              placeholder="Search songs and playlists…" class="media-search-input">
          </label>
        </form>
        <div class="border-t border-slate-200 dark:border-slate-700" :aria-busy="searchBusy">
          <div v-if="results.length" class="max-h-72 overflow-y-auto overscroll-contain" role="list" aria-label="Search results">
            <div v-for="item in results" :key="item.id" role="listitem">
              <button type="button" class="media-result" @click="choose(item)">
                <JellyfinCover :id="item.id" :kind="item.kind" :available="item.has_cover" class="size-9" />
                <span class="min-w-0">
                  <span class="line-clamp-2 font-semibold">{{ item.name }}</span>
                  <span v-if="item.artist || item.album" class="block truncate text-xs text-slate-600 dark:text-slate-300">
                    {{ [item.artist, item.album].filter(Boolean).join(' · ') }}
                  </span>
                </span>
                <span class="media-kind">{{ item.kind === 'playlist' ? 'Playlist' : 'Song' }}</span>
                <span v-if="item.id === selection.id" class="sr-only">Current selection</span>
              </button>
            </div>
          </div>
          <div v-if="searchError" role="alert" class="media-message text-red-800 dark:text-red-300">
            {{ searchError }} <a href="/settings" class="underline">Settings</a>
          </div>
          <div v-else-if="!results.length" role="status" class="media-message text-slate-600 dark:text-slate-300">
            {{ searchBusy ? 'Searching Jellyfin…' : searched ? 'No songs or playlists found.' : '' }}
          </div>
          <div v-if="searchOffset !== null" class="media-picker-footer">
            <button type="button" class="media-quiet-button" :disabled="searchBusy" @click="find(searchOffset)">
              {{ searchBusy ? 'Loading…' : 'Show more results' }}
            </button>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>

<style scoped>
@reference "./style.css";

/* Crepe resets padding, margins, borders, and focus outlines inside the editor. */
.jellyfin-player {
  white-space: normal;
  overflow-wrap: anywhere;
  @apply my-4 grid grid-cols-1 gap-3 rounded-lg border border-slate-200 bg-slate-50 p-3 text-sm sm:p-4 dark:border-slate-700 dark:bg-slate-900;
}

.jellyfin-button {
  @apply w-fit rounded-md border border-slate-300 px-2.5 py-1.5 font-medium hover:bg-slate-100 disabled:opacity-50 dark:border-slate-600 dark:hover:bg-slate-800;
}

.jellyfin-player input[type="range"] {
  @apply h-6 cursor-pointer accent-violet-600 disabled:cursor-default disabled:opacity-50 dark:accent-violet-400;
}

.playback-toggle {
  @apply grid size-9 shrink-0 cursor-pointer place-items-center rounded-md border border-slate-300 text-slate-600 hover:bg-slate-200/60 disabled:cursor-default disabled:opacity-50 dark:border-slate-600 dark:text-slate-300 dark:hover:bg-slate-800;
}

.playback-toggle[aria-pressed="true"],
.playback-toggle[data-active="true"] {
  @apply border-violet-300 bg-violet-100 text-violet-800 hover:bg-violet-200 dark:border-violet-700 dark:bg-violet-950 dark:text-violet-300 dark:hover:bg-violet-900;
}

.media-picker {
  @apply overflow-hidden rounded-lg border border-slate-200 bg-white text-slate-900 dark:border-slate-700 dark:bg-slate-950 dark:text-slate-100;
}

.playlist-disclosure {
  @apply inline-flex items-center gap-1.5;
}

.playlist-songs {
  @apply mt-2;
}

.media-result.playlist-song {
  @apply grid-cols-[2ch_minmax(0,1fr)_auto] disabled:cursor-default disabled:opacity-60;
}

.playlist-song[aria-current="true"] {
  @apply bg-violet-50 text-violet-900 dark:bg-violet-950/50 dark:text-violet-200;
}

.media-picker-header {
  @apply flex items-center justify-between gap-3 px-3 pt-3 sm:px-4;
}

.media-picker-form {
  @apply px-3 pb-3 pt-2 sm:px-4;
}

.media-message {
  @apply px-4 py-5;
}

.media-picker-footer {
  @apply border-t border-slate-200 px-3 py-2 dark:border-slate-700;
}

.media-quiet-button {
  @apply cursor-pointer rounded-md px-2.5 py-1.5 text-xs font-semibold text-slate-600 hover:bg-slate-100 disabled:cursor-default disabled:opacity-50 dark:text-slate-300 dark:hover:bg-slate-800;
}

.media-search-input {
  @apply block min-h-10 w-full appearance-none rounded-md border border-slate-300 bg-slate-50 py-2 pr-3 pl-9 text-sm placeholder:text-slate-500 dark:border-slate-600 dark:bg-slate-900 dark:placeholder:text-slate-400;
}

.media-search-icon {
  @apply pointer-events-none absolute top-1/2 left-3 size-3 -translate-y-2/3 rounded-full border-[1.5px] border-slate-500 dark:border-slate-400;
}

.media-search-icon::after {
  @apply absolute top-full left-full h-px w-1 origin-left rotate-45 bg-slate-500 content-[''] dark:bg-slate-400;
}

.media-result {
  @apply grid min-h-12 w-full cursor-pointer grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-2 px-2 py-2 text-left sm:gap-3 hover:bg-violet-50 dark:hover:bg-violet-950/50 sm:px-4;
}

[role="listitem"] + [role="listitem"] .media-result {
  @apply border-t border-slate-100 dark:border-slate-800;
}

.media-kind {
  @apply rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300;
}

.jellyfin-player input[type="range"]:focus-visible,
.media-search-input:focus,
.media-quiet-button:focus-visible,
.media-result:focus-visible,
.jellyfin-button:focus-visible,
.playback-toggle:focus-visible {
  @apply outline-2 -outline-offset-2 outline-violet-500 dark:outline-violet-400;
}
</style>
