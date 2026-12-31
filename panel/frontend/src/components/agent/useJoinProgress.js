import { computed, ref, watch } from 'vue'
import { fetchAgent } from '../../api'
import { serviceReadBlocked } from '../../api/serviceModel.js'
import { agentSyncStatus, syncFailureReason } from '../../utils/agentHelpers.js'
import { isAgentNeedsUpgrade } from './agentUpgrade.js'

// Discovery proves connectivity only. Check just the selected node until
// the revision is confirmed, the user closes the dialog or action is needed.
export function useJoinProgress(joined, t) {
  const detail = ref(null)
  const failed = ref(false)
  const denied = ref(false)
  const checking = ref(false)
  const retryKey = ref(0)
  const state = computed(() => {
    const agent = detail.value
    if (failed.value) return 'error'
    if (!agent) return 'checking'
    if (agent.status === 'offline') return 'offline'
    if (isAgentNeedsUpgrade(agent)) return 'blocked'
    const sync = agentSyncStatus(agent)
    if (sync !== 'online') return sync
    return agent.current_revision > 0 ? 'synced' : 'unknown'
  })

  watch([joined, retryKey], ([node], previous, onCleanup) => {
    let active = true
    let timer
    let attempts = 0
    onCleanup(() => {
      active = false
      clearTimeout(timer)
    })
    failed.value = false
    checking.value = false
    if (node !== previous?.[0]) {
      detail.value = null
      denied.value = false
    }
    if (!node?.id) return

    async function read() {
      checking.value = true
      try {
        const current = await fetchAgent(node.id)
        if (!active) return
        if (current?.id !== node.id) {
          failed.value = true
          return
        }
        denied.value = false
        detail.value = current
        if (['pending', 'unknown'].includes(state.value) && ++attempts < 20) {
          timer = setTimeout(read, 3000)
        }
      } catch (error) {
        if (!active) return
        if (serviceReadBlocked(error)) {
          detail.value = null
          denied.value = true
        }
        failed.value = true
      } finally {
        if (active) checking.value = false
      }
    }
    read()
  })

  const label = computed(() => {
    if (denied.value) return t('infra.impact.accessLost')
    const agent = detail.value
    switch (state.value) {
      case 'error': return t('agents.impact.joinCheckError')
      case 'checking': return t('agents.impact.joinWaiting')
      case 'offline': return t('agents.impact.joinLost')
      case 'blocked': return t('agents.impact.joinBlocked')
      case 'failed': return [t('agents.impact.joinFail'), syncFailureReason(agent)].filter(Boolean).join(' ')
      case 'pending': return t('agents.impact.joinPending', { current: agent.current_revision > 0 ? agent.current_revision : '—', desired: agent.desired_revision })
      case 'synced': return t('agents.impact.joinConfirmed', { revision: agent.current_revision })
      default: return t('agents.impact.unconfirmed')
    }
  })
  return { state, label, checking, denied, retry: () => { retryKey.value++ } }
}
