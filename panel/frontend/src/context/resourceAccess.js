import { computed, ref, watch } from 'vue'
import { serviceReadBlocked } from '../api/serviceModel.js'
import { useAccessControl } from './useAccessControl.js'

// Older panels did not include permissions in the session response.
// An explicit permission list (including []) always takes precedence.
export function useResourceAccess() {
  const { actor, loading, error, can } = useAccessControl()
  function permission(key) {
    return computed(() => {
      const failure = error?.value
      const legacy = failure?.notFound || Number(failure?.status ?? failure?.response?.status) === 404
      if (serviceReadBlocked(failure) && !legacy) return false
      const permissions = actor?.value?.permissions
      if (!Array.isArray(permissions)) {
        // A failed identity refresh must not promote a read-only session.
        return !loading?.value && (!failure || legacy || key === 'resource.read')
      }
      return can ? can(key) : permissions.includes('*') || permissions.includes(key)
    })
  }
  return {
    canRead: permission('resource.read'),
    canWrite: permission('resource.write'),
    canAdmin: permission('system.admin'),
    canAll: permission('*')
  }
}

// A network failure can leave the last authorized snapshot on screen.
// A denied read withdraws it, including while a later retry is pending or
// fails transiently. Only a successful, non-placeholder read restores it.
export function useResourceResult(query, permitted) {
  const withdrawn = ref(false)
  watch(() => [
    query.error?.value, query.failureReason?.value, query.isError?.value,
    query.isPlaceholderData?.value, query.isFetching?.value, query.data?.value
  ], ([error, reason, failed, placeholder, fetching, data]) => {
    if (serviceReadBlocked(error) || serviceReadBlocked(reason)) withdrawn.value = true
    else if (!error && !failed && !placeholder && !fetching && data !== undefined) withdrawn.value = false
  }, { immediate: true, flush: 'sync' })
  const denied = computed(() => permitted?.value === false || withdrawn.value)
  const data = computed(() => denied.value ? undefined : query.data?.value)
  return { ...query, denied, data }
}
