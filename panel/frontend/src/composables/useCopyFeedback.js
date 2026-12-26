import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { copyText, isCopyableText } from '../utils/clipboard.js'

// The value can change while the browser is asking for clipboard access.
// Only the most recent request for the current value may update the UI.
export function useCopyFeedback(text) {
  const state = ref('idle')
  const copyable = computed(() => isCopyableText(text.value))
  let resetTimer = null
  let request = 0

  function reset() {
    request++
    clearTimeout(resetTimer)
    state.value = 'idle'
  }

  async function copy() {
    if (!copyable.value) return
    const id = ++request
    const value = text.value
    const result = await copyText(value).catch(error => ({ ok: false, error: error?.message }))
    if (id !== request || text.value !== value) return
    clearTimeout(resetTimer)
    if (result?.ok) {
      state.value = 'copied'
      resetTimer = setTimeout(() => { state.value = 'idle' }, 1600)
    } else {
      state.value = 'error'
    }
    return { ok: Boolean(result?.ok), error: result?.error, value }
  }

  watch(text, reset, { flush: 'sync' })
  onBeforeUnmount(reset)
  return { copyable, state, copy, reset }
}
