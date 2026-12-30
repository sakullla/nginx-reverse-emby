<template>
  <BaseModal
    :model-value="true"
    :title="t('agents.ddns.configModalTitle')"
    :subtitle="agent.name || agent.id"
    size="lg"
    :before-close="guardBeforeClose"
    :prevent-close="saving"
    data-test="detail-ddns-modal"
    @update:model-value="emit('close')"
  >
    <div data-testid="detail-ddns-modal-body">
      <AgentDdnsForm
        v-model="draft"
        :saving="saving"
        :status="agent.ddns_status || null"
        :active-domain="agent.ddns_domain || ''"
        :save-error="saveError"
        @save="save"
        @cancel="cancel"
      />
    </div>
  </BaseModal>
  <ConfirmDialog
    v-model="confirmOpen"
    :title="t('agents.ddns.discardTitle')"
    :message="t('agents.ddns.discardBody')"
    :confirm-text="t('agents.detail.traffic.discard')"
    :cancel-text="t('agents.detail.traffic.keepEditing')"
    tone="danger"
    data-test="ddns-unsaved-confirm"
    @confirm="confirmLeave"
    @cancel="cancelLeave"
  />
</template>

<script setup>
import { computed, onScopeDispose, ref } from 'vue'
import { useI18n } from '../../i18n'
import { useUpdateAgent } from '../../hooks/useAgents'
import { usePageDraftGuard } from '../../composables/usePageDraftGuard'
import { useDirtySnapshot } from '../../composables/useUnsavedGuard'
import { useOptionalRouter } from '../../composables/useOptionalRouter'
import { messageStore } from '../../stores/messages'
import BaseModal from '../base/BaseModal.vue'
import ConfirmDialog from '../base/ConfirmDialog.vue'
import AgentDdnsForm from './AgentDdnsForm.vue'
import { normalizeDdnsForm } from './detail/agentDetailFormat'

const props = defineProps({ agent: { type: Object, required: true } })
const emit = defineEmits(['close'])
const { t } = useI18n()
const updateAgent = useUpdateAgent({ silent: true })
const saveError = ref('')
const saving = computed(() => Boolean(updateAgent.isPending?.value))
const draft = ref(normalizeDdnsForm(props.agent.ddns_config))
const { isDirty, markClean } = useDirtySnapshot(draft)
const { confirmOpen, confirmLeave, cancelLeave, guardBeforeClose, requestClose } = usePageDraftGuard({
  router: useOptionalRouter(),
  isDirty,
  saving,
  keepsDraft: (to, from) => to.path === from.path
})
let disposed = false
onScopeDispose(() => { disposed = true })

async function cancel() {
  if (await requestClose()) emit('close')
}

async function save() {
  if (saving.value) return
  saveError.value = ''
  const agentId = props.agent.id
  const form = normalizeDdnsForm(draft.value)
  try {
    await updateAgent.mutateAsync({ agentId, payload: { ddns_config: form } })
    if (disposed || props.agent.id !== agentId) return
    markClean()
    messageStore.success(t('agents.ddns.saveSuccess'))
    emit('close')
  } catch {
    if (!disposed && props.agent.id === agentId) saveError.value = t('agents.ddns.saveFailed')
  }
}
</script>
