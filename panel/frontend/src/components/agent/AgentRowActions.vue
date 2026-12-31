<template>
  <BaseActionMenu
    v-if="canWrite"
    :label="t('agents.table.actionsAria', { name: agent.name || agent.id })"
    :items="items"
    data-testid="agent-row-actions"
    @select="choose"
  />
</template>

<script setup>
import { computed } from 'vue'
import { useResourceAccess } from '../../context/resourceAccess.js'
import { useI18n } from '../../i18n'
import { canDeleteAgent } from '../../utils/agentHelpers'
import { isAgentNeedsUpgrade } from './agentUpgrade'
import BaseActionMenu from '../base/BaseActionMenu.vue'

const props = defineProps({ agent: { type: Object, required: true } })
const emit = defineEmits(['rename', 'delete', 'upgrade'])
const { t } = useI18n()
const { canWrite } = useResourceAccess()
const items = computed(() => {
  const actions = [{ id: 'edit', label: t('agents.table.renameAction'), iconClass: 'i-ph-pencil-simple' }]
  if (isAgentNeedsUpgrade(props.agent)) {
    actions.push({ id: 'upgrade', label: t('agents.upgrade.openGuide'), iconClass: 'i-ph-arrow-circle-up' })
  }
  if (canDeleteAgent(props.agent)) {
    actions.push({ id: 'delete', label: t('agents.table.deleteAction'), tone: 'danger', iconClass: 'i-ph-trash' })
  }
  return actions
})

function choose({ id }) {
  if (!canWrite.value) return
  if (id === 'edit') emit('rename', props.agent)
  if (id === 'upgrade') emit('upgrade', props.agent)
  if (id === 'delete' && canDeleteAgent(props.agent)) emit('delete', props.agent)
}
</script>
