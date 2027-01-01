<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import ThemeToggle from './ThemeToggle.vue'
import { desktopArchitecture, desktopBuilds, desktopWebsitePlatform } from './desktopDownloads'

const platform = desktopWebsitePlatform()
const locationOrigin = window.location.origin
const architecture = ref<Awaited<ReturnType<typeof desktopArchitecture>>>()
const available = ref<string[]>([])
const loading = ref(true)
const builds = computed(() => desktopBuilds.filter(build => available.value.includes(build.file)))
const recommended = computed(() => builds.value.find(build => build.platform === platform &&
  (build.architecture === 'universal' || build.architecture === architecture.value)))
const orderedBuilds = computed(() => [...builds.value].sort((left, right) =>
  Number(right === recommended.value) - Number(left === recommended.value)))

onMounted(async () => {
  const detection = desktopArchitecture().then(value => { architecture.value = value })
  try {
    const response = await fetch('/desktop-builds/manifest.json', { cache: 'no-cache' })
    if (response.ok) {
      const files: unknown = await response.json()
      if (Array.isArray(files)) available.value = files.filter((file): file is string => typeof file === 'string')
    }
  } catch {
    // A deployment can omit the optional desktop builds.
  } finally {
    loading.value = false
  }
  await detection
})
</script>

<template>
  <main class="mx-auto max-w-3xl px-6 py-10 sm:px-8">
    <header class="flex items-center justify-between gap-4">
      <RouterLink to="/" class="font-semibold hover:underline">Serpentmaster</RouterLink>
      <ThemeToggle />
    </header>
    <h1 class="mt-8 text-4xl font-semibold tracking-tight">Download the desktop app</h1>
    <p class="mt-3 text-slate-700 dark:text-slate-300">
      After installing, open Serpentmaster, enter <code class="break-all">{{ locationOrigin }}</code> as the server address, and sign in.
    </p>
    <p v-if="loading" class="mt-6" role="status">Checking available builds…</p>
    <p v-else-if="!builds.length" class="mt-6" role="status">Desktop builds are currently unavailable on this server.</p>
    <template v-else>
      <p v-if="!recommended" class="mt-6 text-sm text-slate-700 dark:text-slate-300">
        {{ architecture
          ? 'This server has no build for your detected operating system and processor.'
          : 'Choose a build that matches your operating system and processor.' }}
      </p>
      <div class="mt-6 space-y-4">
        <section v-for="build in orderedBuilds" :key="build.file"
          class="rounded-xl border border-slate-200 p-5 dark:border-slate-800">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 class="text-xl font-medium">{{ build.name }} <span class="text-sm font-normal">· {{ build.detail }}</span></h2>
            <a :href="'/desktop-builds/' + build.file" download
              class="rounded-md bg-slate-900 px-4 py-2 font-medium text-white dark:bg-slate-200 dark:text-slate-950">
              Download<span class="sr-only"> for {{ build.name }} {{ build.detail }}</span>
            </a>
          </div>
          <p v-if="build === recommended" class="mt-2 text-sm font-medium">Recommended for this computer</p>
          <ol class="mt-4 list-decimal space-y-1 pl-5 text-sm text-slate-700 dark:text-slate-300">
            <template v-if="build.platform === 'mac'">
              <li>Unzip the download and drag Serpentmaster into Applications.</li>
              <li>Open Serpentmaster from Applications. If macOS blocks this prototype build, see
                <a href="https://support.apple.com/en-us/102445" class="underline">Apple’s instructions for opening a trusted app</a>.
              </li>
            </template>
            <template v-else-if="build.platform === 'windows'">
              <li>Save <code>Serpentmaster.exe</code> where you want to keep it, then open it.</li>
              <li>If WebView2 is missing, install the
                <a href="https://developer.microsoft.com/en-us/microsoft-edge/webview2/#download-section" class="underline">Microsoft Edge WebView2 Runtime</a>
                and reopen the app.
              </li>
            </template>
            <template v-else>
              <li>Install GTK 4 and WebKitGTK 6.0. On Ubuntu 24.04, run <code class="break-words">sudo apt install libgtk-4-1 libwebkitgtk-6.0-4</code>.</li>
              <li>Extract the archive, open a terminal in that folder, and run <code>./serpentmaster</code>. Follow <code>linux-install.txt</code> to add Serpentmaster and its icon to your app menu.</li>
            </template>
          </ol>
        </section>
      </div>
    </template>
  </main>
</template>
