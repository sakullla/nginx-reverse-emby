import { getCurrentScope, onScopeDispose, ref, unref, watch } from 'vue'

/** Search inputs wait this long after the last keystroke (02 ADR-7). */
export const SEARCH_DEBOUNCE_MS = 250

/**
 * A ref that follows `source` (a ref, getter or value) after `delay` ms of
 * quiet. The first value is taken immediately. flush() applies the pending
 * value at once (for example on Enter), cancel() drops it.
 */
export function useDebouncedRef(source, delay = SEARCH_DEBOUNCE_MS) {
  const read = () => (typeof source === 'function' ? source() : unref(source))
  const debounced = ref(read())
  let timer = null
  let pending

  function cancel() {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  function flush() {
    if (timer === null) return
    cancel()
    debounced.value = pending
  }

  watch(read, (next) => {
    pending = next
    cancel()
    const wait = Number(unref(delay))
    if (!(wait > 0)) {
      debounced.value = next
      return
    }
    timer = setTimeout(() => {
      timer = null
      debounced.value = pending
    }, wait)
  })

  if (getCurrentScope()) onScopeDispose(cancel)

  return Object.assign(debounced, { flush, cancel })
}
