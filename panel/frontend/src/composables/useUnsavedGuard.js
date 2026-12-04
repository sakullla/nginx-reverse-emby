import { computed, isRef, onUnmounted, ref, unref, watch } from 'vue'

export function normalizeSnapshotValue(value) {
  if (value === null || value === undefined) return value
  if (value instanceof Date) return value.toISOString()
  if (Array.isArray(value)) return value.map(normalizeSnapshotValue)
  if (typeof value === 'object') {
    const out = {}
    for (const key of Object.keys(value).sort()) {
      const next = value[key]
      if (next === undefined || typeof next === 'function') continue
      out[key] = normalizeSnapshotValue(next)
    }
    return out
  }
  return value
}

export function stableSerialize(value) {
  try {
    return JSON.stringify(normalizeSnapshotValue(value))
  } catch {
    return ''
  }
}

export function useDirtySnapshot(source) {
  const resolveValue = () => (typeof source === 'function' ? source() : unref(source))
  const baseline = ref(stableSerialize(resolveValue()))

  const isDirty = computed(() => stableSerialize(resolveValue()) !== baseline.value)

  function markClean(nextValue) {
    const target = arguments.length > 0 ? nextValue : resolveValue()
    baseline.value = stableSerialize(target)
  }

  return {
    baseline,
    isDirty,
    markClean,
  }
}

export function useUnsavedGuard(options = {}) {
  const {
    isDirty: dirtySource = false,
    title = '放弃未保存的修改？',
    message = '有未保存的修改，确认放弃？',
    confirmText = '放弃修改',
    cancelText = '继续编辑',
  } = options

  const confirmOpen = ref(false)
  const confirmTitle = ref(title)
  const confirmMessage = ref(message)
  const confirmActionText = ref(confirmText)
  const cancelActionText = ref(cancelText)

  let pendingResolve = null
  let pendingProceed = null

  function resolveDirty() {
    if (typeof dirtySource === 'function') return Boolean(dirtySource())
    if (isRef(dirtySource)) return Boolean(dirtySource.value)
    return Boolean(dirtySource)
  }

  function settlePending(allowed) {
    const resolver = pendingResolve
    const proceed = pendingProceed
    pendingResolve = null
    pendingProceed = null
    confirmOpen.value = false
    if (allowed && typeof proceed === 'function') {
      proceed()
    }
    if (resolver) {
      resolver(allowed)
    }
  }

  function requestLeave(onProceed) {
    if (!resolveDirty()) {
      if (typeof onProceed === 'function') onProceed()
      return Promise.resolve(true)
    }
    if (pendingResolve) {
      // Keep the existing confirmation open and return a rejected-safe false for duplicate trigger.
      return Promise.resolve(false)
    }
    confirmOpen.value = true
    pendingProceed = typeof onProceed === 'function' ? onProceed : null
    return new Promise((resolve) => {
      pendingResolve = resolve
    })
  }

  function confirmLeave() {
    settlePending(true)
  }

  function cancelLeave() {
    settlePending(false)
  }

  function reset() {
    settlePending(false)
  }

  function guardBeforeClose() {
    return requestLeave()
  }

  watch(confirmOpen, (isOpen) => {
    if (!isOpen && pendingResolve) {
      settlePending(false)
    }
  })

  onUnmounted(() => {
    if (pendingResolve) {
      settlePending(false)
    }
  })

  return {
    confirmOpen,
    confirmTitle,
    confirmMessage,
    confirmText: confirmActionText,
    cancelText: cancelActionText,
    isDirty: computed(() => resolveDirty()),
    requestLeave,
    confirmLeave,
    cancelLeave,
    reset,
    guardBeforeClose,
  }
}
