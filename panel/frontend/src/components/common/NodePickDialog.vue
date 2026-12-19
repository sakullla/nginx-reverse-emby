<template>
  <BaseModal
    :model-value="visible"
    :title="title || t('infra.common.pickOwnerTitle')"
    :subtitle="hint || t('infra.common.pickOwnerHint')"
    size="sm"
    show-footer
    fit-content-on-mobile
    data-test="node-pick-dialog"
    @update:model-value="(open) => { if (!open) onCancel() }"
  >
    <NodePicker
      v-model="picked"
      :kind="kind"
      :require-online="requireOnline"
      :aria-label="title || t('infra.common.pickOwnerTitle')"
      data-testid="node-pick-dialog-picker"
    />
    <template #footer>
      <BaseButton variant="secondary" data-testid="node-pick-dialog-cancel" @click="onCancel">{{ t('infra.common.cancel') }}</BaseButton>
      <BaseButton variant="primary" :disabled="!picked" data-testid="node-pick-dialog-confirm" @click="onConfirm">
        {{ confirmText || t('infra.common.pickOwnerConfirm') }}
      </BaseButton>
    </template>
  </BaseModal>
</template>

<script setup>
// Asks for one node (for example the owner of a new certificate or Relay
// listener in the all-nodes view). The list comes from GET /agents/options
// through NodePicker, so it stays usable with thousands of nodes.
import { ref, watch } from 'vue'
import BaseModal from '../base/BaseModal.vue'
import BaseButton from '../base/BaseButton.vue'
import NodePicker from '../pickers/NodePicker.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  visible: { type: Boolean, default: false },
  title: { type: String, default: '' },
  hint: { type: String, default: '' },
  confirmText: { type: String, default: '' },
  kind: { type: String, default: 'node' },
  requireOnline: { type: Boolean, default: false }
})

const emit = defineEmits(['select', 'cancel'])
const { t } = useI18n()
const picked = ref('')

watch(() => props.visible, (open) => {
  if (open) picked.value = ''
})

function onConfirm() {
  const id = String(picked.value || '').trim()
  if (!id) return
  emit('select', { id })
}

function onCancel() {
  emit('cancel')
}
</script>
