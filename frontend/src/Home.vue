<script setup lang="ts">
import JellyfinSettings from './JellyfinSettings.vue'
import ThemeToggle from './ThemeToggle.vue'
import DesktopDownloadLink from './DesktopDownloadLink.vue'
import { nextTick, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from './stores/auth'
import { useEditorSettings } from './stores/editorSettings'

const auth = useAuth()
const editorSettings = useEditorSettings()
const route = useRoute()
const router = useRouter()
const loading = ref(true)
const ready = ref(false)
const busy = ref(false)
const registering = ref(false)
const username = ref('')
const password = ref('')
const passwordInput = ref<HTMLInputElement | null>(null)
const error = ref('')
const notice = ref('')

async function initialize() {
  loading.value = true
  error.value = ''
  try {
    await auth.refresh()
    if (route.name === 'home') {
      await router.replace({ name: auth.user ? 'workspace' : 'profile' })
    }
    ready.value = true
  } catch {
    error.value = 'Could not reach the account service. Try again.'
  } finally {
    loading.value = false
  }
}

function showForm(register: boolean) {
  registering.value = register
  password.value = ''
  error.value = ''
  notice.value = ''
}

function signInDestination() {
  const redirect = route.query.redirect
  if (typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//')) {
    const destination = router.resolve(redirect)
    if (destination.matched.length && destination.name !== 'home' && destination.name !== 'profile') {
      return destination.fullPath
    }
  }
  return { name: route.path === '/settings' ? 'profile' : 'workspace' }
}

async function submit() {
  busy.value = true
  error.value = ''
  notice.value = ''
  try {
    const credentials = { username: username.value, password: password.value }
    if (registering.value) {
      await auth.register(credentials)
      showForm(false)
      notice.value = 'Account created. Sign in to continue.'
      busy.value = false
      await nextTick()
      passwordInput.value?.focus()
    } else {
      await auth.login(credentials)
      password.value = ''
      await router.replace(signInDestination())
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'The request failed. Try again.'
  } finally {
    busy.value = false
  }
}

async function logout(everywhere = false) {
  busy.value = true
  error.value = ''
  try {
    if (everywhere) await auth.logoutEverywhere()
    else await auth.logout()
    showForm(false)
    username.value = ''
    notice.value = everywhere ? 'You signed out everywhere.' : 'You signed out.'
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Could not sign out. Try again.'
  } finally {
    busy.value = false
  }
}

onMounted(initialize)
</script>

<template>
  <main class="mx-auto px-6"
    :class="ready && auth.user ? 'max-w-3xl py-6 sm:px-8' : 'max-w-md py-16 sm:py-24'">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-4xl font-semibold tracking-tight">{{ ready && auth.user ? 'Profile & settings' : 'Serpentmaster' }}</h1>
      <div class="flex items-center gap-3">
        <DesktopDownloadLink />
        <ThemeToggle />
      </div>
    </header>

    <p v-if="loading" class="mt-6 text-slate-700 dark:text-slate-300" role="status">Checking your session…</p>
    <p v-if="error" class="mt-4 text-red-800 dark:text-red-300" role="alert">{{ error }}</p>
    <p v-if="notice" class="mt-4 text-slate-700 dark:text-slate-300" role="status">{{ notice }}</p>

    <button v-if="!loading && !ready" class="mt-4 underline" type="button" @click="initialize">
      Try again
    </button>

    <section v-if="ready && auth.user" class="mt-6" aria-labelledby="account-heading">
      <h2 id="account-heading" class="text-xl font-medium">Signed in as {{ auth.user.username }}</h2>
      <RouterLink to="/editor" class="mt-4 mr-4 inline-block font-medium underline">Open workspace</RouterLink>
      <button class="mt-4 rounded bg-slate-900 dark:bg-slate-200 px-4 py-2 text-white dark:text-slate-950 disabled:opacity-60" type="button" :disabled="busy" @click="logout(false)">
        {{ busy ? 'Signing out…' : 'Sign out' }}
      </button>
      <button class="mt-4 ml-3 rounded border border-slate-500 px-4 py-2 disabled:opacity-60" type="button" :disabled="busy" @click="logout(true)">
        Sign out everywhere
      </button>
    </section>

    <section v-else-if="ready" class="mt-6" aria-labelledby="auth-heading">
      <h2 id="auth-heading" class="text-xl font-medium">{{ registering ? 'Create an account' : 'Sign in' }}</h2>
      <form class="mt-4 space-y-4" @submit.prevent="submit">
        <div>
          <label for="username" class="block font-medium">Username</label>
          <input
            id="username" v-model="username" class="mt-1 w-full rounded border border-slate-500 px-3 py-2"
            name="username" autocomplete="username" autocapitalize="none" required :maxlength="registering ? 32 : 64"
            :pattern="registering ? '[A-Za-z0-9_]{3,32}' : undefined"
            :aria-describedby="registering ? 'username-help' : undefined" :disabled="busy"
          >
          <p v-if="registering" id="username-help" class="mt-1 text-sm text-slate-700 dark:text-slate-300">3–32 letters, digits, or underscores.</p>
        </div>
        <div>
          <label for="password" class="block font-medium">Password</label>
          <input
            id="password" ref="passwordInput" v-model="password" class="mt-1 w-full rounded border border-slate-500 px-3 py-2"
            name="password" type="password" :autocomplete="registering ? 'new-password' : 'current-password'"
            required :minlength="registering ? 15 : 1" :aria-describedby="registering ? 'password-help' : undefined"
            :disabled="busy"
          >
          <p v-if="registering" id="password-help" class="mt-1 text-sm text-slate-700 dark:text-slate-300">Use at least 15 characters.</p>
        </div>
        <button class="rounded bg-slate-900 dark:bg-slate-200 px-4 py-2 text-white dark:text-slate-950 disabled:opacity-60" type="submit" :disabled="busy">
          {{ busy ? 'Submitting…' : registering ? 'Create account' : 'Sign in' }}
        </button>
      </form>
      <button v-if="auth.registrationEnabled" class="mt-4 underline" type="button" :disabled="busy" @click="showForm(!registering)">
        {{ registering ? 'Back to sign in' : 'Create an account' }}
      </button>
    </section>

    <section v-if="ready && auth.user" class="mt-8" aria-labelledby="editor-settings-heading">
      <h2 id="editor-settings-heading" class="text-xl font-medium">Editor</h2>
      <label class="mt-3 flex items-center gap-2 font-medium">
        <input type="checkbox" :checked="editorSettings.autosave" aria-describedby="autosave-help"
          @change="editorSettings.setAutosave(($event.target as HTMLInputElement).checked)">
        Autosave page edits
      </label>
      <p id="autosave-help" class="mt-1 text-sm text-slate-700 dark:text-slate-300">
        Save changes after about a second and a half of inactivity. This preference applies in this browser.
      </p>
    </section>
    <JellyfinSettings v-if="ready && auth.user" />
  </main>
</template>
