import { watch } from 'vue'
import { useUnsavedGuard } from './useUnsavedGuard'

// Cover the drawer close button, browser Back and refresh with one decision.
// Do not intercept an authentication redirect after the session has ended.
export function usePageDraftGuard({ router, isDirty, saving, keepsDraft }) {
  const guard = useUnsavedGuard({ isDirty })

  function beforeUnload(event) {
    event.preventDefault()
    event.returnValue = ''
  }

  function requestClose() {
    if (saving.value) return false
    return guard.requestLeave()
  }

  watch(() => guard.isDirty.value || saving.value, (active, _, onCleanup) => {
    if (!active) return
    const unregister = router?.beforeEach?.((to, from) => {
      if (to.name === 'login' || to.name === 'setup' || keepsDraft(to, from)) return true
      return requestClose()
    })
    window.addEventListener('beforeunload', beforeUnload)
    onCleanup(() => {
      unregister?.()
      window.removeEventListener('beforeunload', beforeUnload)
    })
  }, { immediate: true })

  return { ...guard, requestClose }
}
