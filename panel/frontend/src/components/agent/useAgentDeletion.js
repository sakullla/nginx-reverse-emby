import { ref } from 'vue'
import { useI18n } from '../../i18n/index.js'
import { useDeleteAgent } from '../../hooks/useAgents'
import { canDeleteAgent } from '../../utils/agentHelpers.js'
import { formatResourceInUseError } from '../relay/serviceReferences.js'

export function useAgentDeletion(onDeleted) {
  const { t } = useI18n()
  const mutation = useDeleteAgent()
  const deletingAgent = ref(null)
  const deleting = ref(false)
  const deleteError = ref('')

  function startDelete(agent) {
    if (deleting.value || !canDeleteAgent(agent)) return
    deletingAgent.value = agent
    deleteError.value = ''
  }

  function cancelDelete() {
    if (deleting.value) return
    deletingAgent.value = null
    deleteError.value = ''
  }

  async function confirmDelete() {
    const target = deletingAgent.value
    if (!canDeleteAgent(target) || deleting.value) return
    deleting.value = true
    deleteError.value = ''
    try {
      await mutation.mutateAsync(target.id)
    } catch (error) {
      deleteError.value = formatResourceInUseError(error, t('infra.common.deleteFailed'), t)
      return
    } finally {
      deleting.value = false
    }
    deletingAgent.value = null
    onDeleted?.(target.id)
  }

  return { deletingAgent, deleting, deleteError, startDelete, cancelDelete, confirmDelete }
}
