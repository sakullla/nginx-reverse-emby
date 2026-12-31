import { computed, inject, ref, toRaw, watch } from 'vue'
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
    resolving: computed(() => Boolean(loading?.value && !actor?.value)),
    canRead: permission('resource.read'),
    canWrite: permission('resource.write'),
    canAdmin: permission('system.admin'),
    canAll: permission('*')
  }
}

// Vue Query exposes the result, but its query key can change with the route
// or filters. Match the actual failed request, including its first retry,
// so we never discard a new selection or an unrelated successful snapshot.
function withdrawSnapshot(cache, failure) {
  if (!cache) return
  const cause = toRaw(failure)
  for (const query of cache.findAll({
    predicate: ({ state }) => state.data !== undefined &&
      (state.error === cause || state.fetchFailureReason === cause)
  })) {
    // Keep the error and running request. resetQueries would also retry it.
    query.setState({ data: undefined, dataUpdatedAt: 0 })
  }
}

// A network failure can leave the last authorized snapshot on screen.
// A denied read withdraws it, including while a later retry is pending or
// fails transiently. Only a successful, non-placeholder read restores it.
export function useResourceResult(query, permitted) {
  const cache = inject('VUE_QUERY_CLIENT', null)?.getQueryCache?.()
  const withdrawn = ref(false)
  watch(() => [
    query.error?.value, query.failureReason?.value, query.isError?.value,
    query.isPlaceholderData?.value, query.isFetching?.value, query.data?.value
  ], ([error, reason, failed, placeholder, fetching, data]) => {
    const failure = serviceReadBlocked(reason) ? reason : error
    if (serviceReadBlocked(failure)) {
      withdrawn.value = true
      if (data !== undefined) withdrawSnapshot(cache, failure)
    } else if (!error && !failed && !placeholder && !fetching && data !== undefined) {
      withdrawn.value = false
    }
  }, { immediate: true, flush: 'sync' })
  const denied = computed(() => permitted?.value === false || withdrawn.value)
  // The observer can reuse the previous filter's rows as a placeholder
  // independently of the query cache. They cannot authorize this result.
  const data = computed(() => denied.value || query.isPlaceholderData?.value ? undefined : query.data?.value)
  return { ...query, denied, data }
}
