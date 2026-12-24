<script setup lang="ts">
import { preference, setThemePreference } from './theme'

const options = [
  { value: 'light', label: 'Light' },
  { value: 'system', label: 'System' },
  { value: 'dark', label: 'Dark' },
] as const
</script>

<template>
  <div role="group" aria-label="Color theme"
    class="relative inline-flex shrink-0 items-center rounded-full border border-slate-300 bg-slate-100 p-0.5 shadow-inner dark:border-slate-600 dark:bg-slate-800">
    <span aria-hidden="true"
      class="pointer-events-none absolute top-0.5 size-7 rounded-full bg-white shadow-sm motion-safe:transition-[inset-inline-start] motion-safe:duration-200 motion-safe:ease-out dark:bg-slate-600"
      :class="{ 'start-0.5': preference === 'light', 'start-[calc(var(--spacing)*7.5)]': preference === 'system', 'start-[calc(var(--spacing)*14.5)]': preference === 'dark' }"
    />
    <button v-for="option in options" :key="option.value" type="button"
      :aria-label="option.label" :aria-pressed="preference === option.value"
      :data-tooltip="option.value === 'system' ? 'Use system appearance' : option.label + ' mode'"
      class="relative grid size-7 place-items-center rounded-full text-slate-600 hover:text-slate-950 focus-visible:outline-2 focus-visible:outline-sky-600 aria-pressed:text-slate-950 dark:text-slate-400 dark:hover:text-white dark:focus-visible:outline-sky-400 dark:aria-pressed:text-white"
      @click="setThemePreference(option.value)">
        <svg v-if="option.value === 'light'" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
          stroke-linecap="round" class="size-4">
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5" />
        </svg>
        <svg v-else-if="option.value === 'system'" aria-hidden="true" viewBox="0 0 24 24" fill="none"
          stroke="currentColor" stroke-width="1.75" stroke-linecap="round" class="size-4">
          <rect x="3" y="4" width="18" height="13" rx="2" />
          <path d="M12 17v4m-4 0h8" />
        </svg>
        <svg v-else aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"
          stroke-linejoin="round" class="size-4">
          <path d="M20.9 13.3A9 9 0 0 1 10.7 3.1 9 9 0 1 0 20.9 13.3Z" />
        </svg>
    </button>
  </div>
</template>
