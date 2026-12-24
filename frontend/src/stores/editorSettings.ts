import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { useAuth } from './auth'

export const useEditorSettings = defineStore('editorSettings', () => {
  const auth = useAuth()
  const storageKey = computed(() => auth.user && `serpentmaster.autosave.${auth.user.id}`)
  const autosave = ref(true)

  watch(storageKey, (key) => {
    try {
      autosave.value = !key || localStorage.getItem(key) !== 'false'
    } catch {
      autosave.value = true
    }
  }, { immediate: true, flush: 'sync' })

  function setAutosave(enabled: boolean) {
    autosave.value = enabled
    try {
      if (storageKey.value) localStorage.setItem(storageKey.value, String(enabled))
    } catch {
      // The preference still applies for the current session.
    }
  }

  return { autosave, setAutosave }
})
