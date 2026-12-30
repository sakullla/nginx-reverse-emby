import { computed, onScopeDispose, ref, watch } from 'vue'
import { systemInfoQuery } from '../../hooks/useSystemInfo'
import { createPkiEnrollmentToken } from '../../api/pki'

// Each opening, change of token type or reissue owns a single request.
// A late response must never make an older credential available for copying.
export function useJoinCredentials(queryClient) {
  const useOneTimeToken = ref(true)
  const enrollmentToken = ref(null)
  const fixedToken = ref('')
  const busy = ref(false)
  const errorKey = ref('')
  const now = ref(Date.now())
  const expiresAt = computed(() => Date.parse(enrollmentToken.value?.expires_at || ''))
  const expired = computed(() => now.value >= expiresAt.value)
  const secondsLeft = computed(() => Math.ceil((expiresAt.value - now.value) / 1000))
  const activeToken = computed(() => {
    if (!useOneTimeToken.value) return fixedToken.value
    return expired.value ? '' : String(enrollmentToken.value?.token || '').trim()
  })
  let request = 0

  function checkTime() {
    now.value = Date.now()
    return Boolean(activeToken.value)
  }

  watch(expiresAt, (end, _, onCleanup) => {
    if (!Number.isFinite(end)) return
    let timer
    const update = () => {
      clearTimeout(timer)
      if (!checkTime()) return
      const delay = secondsLeft.value <= 3600 ? 1000 : 60000
      timer = setTimeout(update, Math.min(end - now.value, delay))
    }
    update()
    document.addEventListener('visibilitychange', update)
    onCleanup(() => {
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', update)
    })
  })

  function clear() {
    request++
    enrollmentToken.value = null
    fixedToken.value = ''
    busy.value = false
    errorKey.value = ''
  }

  async function load(oneTime) {
    clear()
    const id = request
    useOneTimeToken.value = oneTime
    busy.value = true
    try {
      if (oneTime) {
        const token = await createPkiEnrollmentToken({ scope: 'new_agent' })
        if (request !== id) return
        now.value = Date.now()
        if (!String(token?.token || '').trim()) {
          errorKey.value = 'tokenEmptyError'
        } else if (token.expires_at && !Number.isFinite(Date.parse(token.expires_at))) {
          errorKey.value = 'tokenErrorFallback'
        } else {
          enrollmentToken.value = token
        }
      } else {
        const info = await (queryClient ? queryClient.fetchQuery(systemInfoQuery) : systemInfoQuery.queryFn())
        if (request === id) fixedToken.value = String(info?.master_register_token || '').trim()
      }
    } catch {
      if (request === id) errorKey.value = oneTime ? 'tokenErrorFallback' : 'statusFixedMissing'
    } finally {
      if (request === id) busy.value = false
    }
  }

  onScopeDispose(clear)
  return { useOneTimeToken, enrollmentToken, busy, errorKey, activeToken, expired, expiresAt, secondsLeft, checkTime, load, clear }
}
