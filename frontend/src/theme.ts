import { ref } from 'vue'

type ThemePreference = 'light' | 'dark' | 'system'

const root = document.documentElement
const systemTheme = matchMedia('(prefers-color-scheme: dark)')
const saved = root.dataset.themePreference

export const preference = ref<ThemePreference>(saved === 'light' || saved === 'dark' ? saved : 'system')

function applyTheme() {
  root.dataset.theme = preference.value === 'system'
    ? (systemTheme.matches ? 'dark' : 'light')
    : preference.value
}

export function setThemePreference(value: ThemePreference) {
  preference.value = value
  applyTheme()
  try {
    localStorage.setItem('serpentmaster.theme', value)
  } catch {
    // The theme still applies for the current visit.
  }
}

applyTheme()
systemTheme.addEventListener('change', applyTheme)
