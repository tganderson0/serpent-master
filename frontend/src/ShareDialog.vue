<script setup lang="ts">
import { nextTick, onMounted, onScopeDispose, ref } from 'vue'
import PageActionIcon from './PageActionIcon.vue'
import { createShare, listShares, revokeShare, updateShareRole, type ShareEntry, type ShareKind } from './workspaceApi'

const props = defineProps<{ target: { kind: ShareKind; id: string; label: string } }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
const entries = ref<ShareEntry[]>([])
const username = ref('')
const role = ref<'view' | 'edit'>('view')
const singleUse = ref(false)
const expiration = ref('')
const manualCopyLink = ref('')
const loaded = ref(false)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const request = new AbortController()
const control = 'rounded-md border border-slate-300 px-2 py-1.5 dark:border-slate-600 dark:bg-slate-950'
const button = 'rounded-md border border-slate-300 px-3 py-1.5 hover:bg-slate-100 disabled:opacity-50 dark:border-slate-600 dark:hover:bg-slate-800'

async function refresh() {
  const { kind, id } = props.target
  entries.value = (await listShares(kind, id, request.signal)).shares ?? []
  loaded.value = true
}

async function perform(action: () => Promise<void>) {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    await action()
  } catch (cause) {
    if (!request.signal.aborted) error.value = cause instanceof Error ? cause.message : 'Sharing request failed.'
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  dialog.value?.showModal()
  void perform(refresh)
})
onScopeDispose(() => request.abort())

async function grant() {
  const name = username.value.trim()
  if (!name) return
  await perform(async () => {
    await createShare(props.target.kind, props.target.id, { role: role.value, username: name })
    username.value = ''
    await refresh()
  })
}

function linkURL(id: string) {
  return new URL(`/share/${id}`, window.location.origin).href
}

async function showLink(id: string) {
  manualCopyLink.value = id
  await nextTick()
  dialog.value?.querySelector<HTMLInputElement>('input[data-share-url]')?.focus()
}

async function createLink() {
  await perform(async () => {
    await createShare(props.target.kind, props.target.id, {
      role: role.value,
      single_use: singleUse.value,
      expires_at: expiration.value ? new Date(expiration.value).toISOString() : undefined,
    })
    await refresh()
    notice.value = 'Link created.'
  })
}

async function copyLink(id: string) {
  try {
    await navigator.clipboard.writeText(linkURL(id))
    manualCopyLink.value = ''
    notice.value = 'Link copied.'
  } catch {
    await showLink(id)
    notice.value = 'Select and copy the link.'
  }
}

function changeRole(entry: ShareEntry, event: Event) {
  const select = event.target as HTMLSelectElement
  const role = select.value as ShareEntry['role']
  select.value = entry.role
  void perform(async () => {
    await updateShareRole(props.target.kind, props.target.id, entry.id, { role })
    await refresh()
  })
}

function revoke(entry: ShareEntry) {
  if (!entry.username && !window.confirm('Revoke this link and all access granted through it?')) return
  void perform(async () => {
    await revokeShare(props.target.kind, props.target.id, entry.id)
    if (manualCopyLink.value === entry.id) manualCopyLink.value = ''
    await refresh()
  })
}

function linkStatus(entry: ShareEntry) {
  if (entry.consumed) return 'Used'
  if (entry.expires_at && Date.parse(entry.expires_at) <= Date.now()) return 'Expired'
  const usage = entry.single_use ? 'Single use' : 'Unlimited uses'
  return entry.expires_at ? `${usage} · Expires ${new Date(entry.expires_at).toLocaleString()}` : `${usage} · No expiration`
}
</script>

<template>
  <dialog ref="dialog" aria-labelledby="sharing-title" @close="emit('close')"
    @cancel="busy && $event.preventDefault()"
    class="m-auto max-h-[90dvh] w-[calc(100%-2rem)] max-w-xl rounded-xl border border-slate-200 bg-white p-5 text-slate-900 shadow-xl backdrop:bg-slate-950/50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
    <div class="flex items-start justify-between gap-3">
      <h2 id="sharing-title" class="break-words text-lg font-semibold">Share {{ target.label }}</h2>
      <button :class="button" :disabled="busy" @click="dialog?.close()">Close</button>
    </div>
    <div class="mt-4 space-y-4 text-sm">
      <p v-if="target.kind === 'folder'">Access applies to current and future items in this folder.</p>
      <section aria-labelledby="sharing-access-title" class="space-y-2 border-b border-slate-200 pb-4 dark:border-slate-700">
        <h3 id="sharing-access-title" class="font-semibold">Existing access and links</h3>
        <p v-if="error" class="text-red-800 dark:text-red-300" role="alert">{{ error }}</p>
        <p v-if="!loaded && busy" role="status">Loading access…</p>
        <p v-else-if="loaded && !entries.length" class="text-slate-600 dark:text-slate-400">No shares yet.</p>
        <p v-if="notice" role="status">{{ notice }}</p>
        <ul v-if="entries.length" class="space-y-2">
          <li v-for="entry in entries" :key="entry.id" class="space-y-2">
            <div class="flex flex-wrap items-center gap-2">
              <div class="min-w-0 flex-1">
                <p v-if="entry.username" class="break-words">{{ entry.username }}</p>
                <template v-else>
                  <p>Share link · {{ entry.role === 'view' ? 'Can view' : 'Can edit' }}</p>
                  <p class="text-xs text-slate-600 dark:text-slate-400">{{ linkStatus(entry) }}</p>
                </template>
              </div>
              <select v-if="entry.username" :value="entry.role" :aria-label="`Permission for ${entry.username}`"
                :class="control" :disabled="busy" @change="changeRole(entry, $event)">
                <option value="view">Can view</option>
                <option value="edit">Can edit</option>
              </select>
              <button v-else :class="[button, 'inline-flex items-center gap-2']" :disabled="busy" @click="copyLink(entry.id)">
                <PageActionIcon name="link" class="size-4" />
                Copy link
              </button>
              <button :class="button" :disabled="busy" @click="revoke(entry)">Revoke</button>
            </div>
            <input v-if="manualCopyLink === entry.id" data-share-url :value="linkURL(entry.id)" readonly
              aria-label="Share link" :class="[control, 'w-full']" @focus="($event.target as HTMLInputElement).select()">
          </li>
        </ul>
      </section>
      <label class="flex items-center gap-2">
        Permission
        <select v-model="role" :class="control" :disabled="busy">
          <option value="view">Can view</option>
          <option value="edit">Can edit</option>
        </select>
      </label>
      <form class="flex flex-wrap items-end gap-2" @submit.prevent="grant">
        <label class="grid min-w-0 flex-1 gap-1">
          Username
          <input v-model="username" :class="control" maxlength="120" required :disabled="busy">
        </label>
        <button :class="button" :disabled="busy || !username.trim()">Grant access</button>
      </form>
      <form class="space-y-2 border-t border-slate-200 pt-3 dark:border-slate-700" @submit.prevent="createLink">
        <h3 class="font-semibold">Share link</h3>
        <label class="flex items-center gap-2">
          <input v-model="singleUse" type="checkbox" :disabled="busy"> Single use
        </label>
        <label class="flex flex-wrap items-center gap-2">
          Expiration (optional)
          <input v-model="expiration" type="datetime-local" :class="control" :disabled="busy">
        </label>
        <button :class="[button, 'inline-flex items-center gap-2']" :disabled="busy">
          <PageActionIcon name="link" class="size-4" />
          Create link
        </button>
      </form>
    </div>
  </dialog>
</template>
