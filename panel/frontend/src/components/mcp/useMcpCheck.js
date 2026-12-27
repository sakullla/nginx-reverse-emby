import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from '../../i18n'
import { checkMcp } from '../settings/mcpModel'

function diagnosis(err, timedOut) {
  if (timedOut || err?.name === 'AbortError') return 'checkTimeout'
  if ([401, 403, 404].includes(err?.status)) return 'check' + err.status
  if (!err?.status && !err?.protocol) return 'checkNetwork'
  return 'checkFailed'
}

export function useMcpCheck() {
  const { t } = useI18n()
  const checking = ref(false)
  const result = ref(null)
  const error = ref('')
  let controller = null

  function reset() {
    controller?.abort()
    controller = null
    checking.value = false
    result.value = null
    error.value = ''
  }

  async function check(token = '') {
    if (checking.value) return
    reset()
    const request = new AbortController()
    controller = request
    checking.value = true
    const timeout = setTimeout(() => request.abort(), 10000)
    try {
      const response = await checkMcp(token, request.signal)
      if (controller === request && !request.signal.aborted) result.value = response
    } catch (err) {
      if (controller === request) error.value = t('mcpCenter.errors.' + diagnosis(err, request.signal.aborted))
    } finally {
      clearTimeout(timeout)
      if (controller === request) {
        controller = null
        checking.value = false
      }
    }
  }

  onBeforeUnmount(reset)
  return { checking, result, error, check, reset }
}
