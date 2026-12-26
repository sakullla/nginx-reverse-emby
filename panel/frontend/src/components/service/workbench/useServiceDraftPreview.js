import { onScopeDispose, ref, shallowRef } from 'vue'
import { useServicePreview } from '../../../hooks/useServices'
import { PREVIEW_DEBOUNCE_MS } from '../composer/serviceTemplates'

// The page and drawer both validate in the background. Confirming should use
// the result for this exact input, including a request already in progress.
export function useServiceDraftPreview() {
  const preview = useServicePreview()
  const previewData = shallowRef(null)
  const previewLoading = ref(false)
  const previewFailed = ref(false)
  let activeKey = ''
  let timer
  let pending

  function resetPreview() {
    clearTimeout(timer)
    pending?.controller.abort()
    pending = undefined
    activeKey = ''
    previewData.value = null
    previewLoading.value = false
    previewFailed.value = false
  }

  async function runPreview(input, key) {
    if (activeKey !== key) resetPreview()
    activeKey = key
    clearTimeout(timer)
    if (pending) return pending.promise
    const controller = new AbortController()
    previewLoading.value = true
    previewFailed.value = false
    const task = { controller }
    pending = task
    task.promise = Promise.resolve().then(() => {
      if (controller.signal.aborted) return
      return preview.mutateAsync({ input, signal: controller.signal })
    }).then(result => {
      if (pending === task) previewData.value = result
      return result
    }).catch(error => {
      if (pending === task) {
        previewFailed.value = true
        previewData.value = null
      }
      throw error
    }).finally(() => {
      if (pending !== task) return
      pending = undefined
      previewLoading.value = false
    })
    return task.promise
  }

  function schedulePreview(input, ready) {
    if (!ready) return resetPreview()
    const key = JSON.stringify(input)
    if (activeKey === key) return
    resetPreview()
    activeKey = key
    previewLoading.value = true
    timer = setTimeout(() => {
      // A failed background check is non-blocking. The review step can retry.
      runPreview(input, key).catch(() => {})
    }, PREVIEW_DEBOUNCE_MS)
  }

  function finalPreview(input) {
    const key = JSON.stringify(input)
    if (activeKey === key && previewData.value?.valid) return previewData.value
    return runPreview(input, key)
  }

  onScopeDispose(resetPreview)
  return { previewData, previewLoading, previewFailed, schedulePreview, finalPreview, resetPreview }
}
