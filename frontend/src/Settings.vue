<script setup lang="ts">
import { onMounted, onScopeDispose, ref } from 'vue'
import ThemeToggle from './ThemeToggle.vue'
import { connectJellyfin, disconnectJellyfin, getJellyfinSettings } from './jellyfinApi'
import { WorkspaceError } from './workspaceApi'

const servers = ref<string[]>([])
const connectedServer = ref('')
const server = ref('')
const username = ref('')
const password = ref('')
const loading = ref(true)
const loaded = ref(false)
const signedOut = ref(false)
const busy = ref(false)
const notice = ref('')
const error = ref('')
const controller = new AbortController()

function showError(cause: unknown) {
  if (cause instanceof WorkspaceError && cause.status === 401) signedOut.value = true
  error.value = cause instanceof Error ? cause.message : 'The Jellyfin request failed.'
}

onMounted(async () => {
  try {
    const settings = await getJellyfinSettings(controller.signal)
    servers.value = settings.servers ?? []
    connectedServer.value = settings.server_url
    server.value = servers.value.find((url) => url === connectedServer.value) ?? servers.value[0] ?? ''
    loaded.value = true
  } catch (cause) {
    if (!controller.signal.aborted) showError(cause)
  } finally {
    loading.value = false
  }
})
onScopeDispose(() => controller.abort())

async function connect() {
  if (busy.value || !server.value) return
  busy.value = true
  notice.value = ''
  error.value = ''
  try {
    const settings = await connectJellyfin({
      server_url: server.value, username: username.value.trim(), password: password.value,
    })
    connectedServer.value = settings.server_url
    username.value = ''
    notice.value = 'Jellyfin connection saved.'
  } catch (cause) {
    showError(cause)
  } finally {
    password.value = ''
    busy.value = false
  }
}

async function disconnect() {
  if (busy.value) return
  busy.value = true
  notice.value = ''
  error.value = ''
  try {
    await disconnectJellyfin()
    connectedServer.value = ''
    username.value = ''
    password.value = ''
    notice.value = 'Jellyfin disconnected.'
  } catch (cause) {
    showError(cause)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="mx-auto max-w-3xl px-4 py-6 sm:px-8">
    <header class="flex h-16 items-center justify-between border-b border-slate-200 dark:border-slate-800">
      <RouterLink :to="{ name: 'workspace' }" class="font-semibold hover:underline">Back to workspace</RouterLink>
      <ThemeToggle />
    </header>
    <h1 class="mt-8 text-3xl font-semibold tracking-tight">Settings</h1>
    <p v-if="loading" role="status" class="mt-4">Loading settings…</p>
    <p v-if="signedOut" class="mt-4"><RouterLink :to="{ name: 'profile' }" class="underline">Sign in to manage your settings</RouterLink></p>
    <p v-else-if="error" role="alert" class="mt-4 text-red-800 dark:text-red-300">{{ error }}</p>

    <section v-if="loaded && !signedOut" class="mt-6 space-y-4 rounded-lg border border-slate-200 p-5 dark:border-slate-800">
      <h2 class="text-xl font-semibold">Jellyfin</h2>
      <p v-if="connectedServer" class="break-all text-sm">Connected to {{ connectedServer }}</p>
      <p v-if="connectedServer && !servers.includes(connectedServer)" class="text-sm">This server is no longer available. Choose another server or disconnect.</p>
      <p v-if="!servers.length" class="text-sm">No Jellyfin servers are available. Ask your Serpentmaster administrator to configure one.</p>
      <form v-else class="space-y-4" @submit.prevent="connect">
        <fieldset :disabled="busy" class="space-y-3 disabled:opacity-60">
          <label class="block text-sm font-medium">
            Server
            <select v-model="server" required class="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 dark:border-slate-600">
              <option v-for="url in servers" :key="url" :value="url">{{ url }}</option>
            </select>
          </label>
          <label class="block text-sm font-medium">
            Jellyfin username
            <input v-model="username" required maxlength="256" autocomplete="username"
              class="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 dark:border-slate-600">
          </label>
          <label class="block text-sm font-medium">
            Jellyfin password
            <input v-model="password" type="password" maxlength="1024" autocomplete="current-password"
              class="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 dark:border-slate-600">
          </label>
          <button type="submit" class="rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white dark:bg-slate-200 dark:text-slate-950">
            {{ connectedServer ? 'Update connection' : 'Connect Jellyfin' }}
          </button>
        </fieldset>
      </form>
      <button v-if="connectedServer" type="button" :disabled="busy" @click="disconnect"
        class="rounded-md border border-slate-300 px-4 py-2 text-sm dark:border-slate-600 disabled:opacity-60">
        Disconnect
      </button>
      <p v-if="busy || notice" role="status" class="text-sm">{{ busy ? 'Updating connection…' : notice }}</p>
    </section>
  </main>
</template>
