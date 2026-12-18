<template>
  <div class="composer-nodes" data-testid="composer-nodes">
    <div class="composer-nodes__line">
      <span class="composer-nodes__icon i-ph-path" aria-hidden="true"></span>
      <p class="composer-nodes__summary" data-testid="composer-nodes-summary">{{ summaryText }}</p>
      <BaseButton
        variant="ghost"
        size="sm"
        :aria-expanded="isOpen ? 'true' : 'false'"
        :aria-controls="panelId"
        data-testid="composer-nodes-toggle"
        @click="setOpen(!isOpen)"
      >
        {{ isOpen ? t('serviceWizard.composer.nodesDone') : (multiNode ? t('serviceWizard.composer.nodesChange') : t('serviceWizard.composer.routeOptions')) }}
      </BaseButton>
    </div>

    <BaseCallout
      v-if="selectedEntryAgent && selectedEntryAgent.status !== 'online'"
      tone="danger"
      compact
      data-testid="wizard-entry-offline-warning"
    >
      {{ t('serviceWizard.backendStep.nodeOfflineWarning') }}
    </BaseCallout>

    <BaseCallout
      v-if="hasNeedsUpgradeNode"
      tone="warning"
      compact
      data-testid="wizard-needs-upgrade-warning"
    >
      {{ t('serviceWizard.backendStep.nodeNeedsUpgradeWarning') }}
    </BaseCallout>

    <p v-if="!isOpen && nodeError" class="composer-nodes__error" role="alert">{{ nodeError }}</p>

    <div v-show="isOpen" :id="panelId" class="composer-nodes__panel" data-testid="composer-nodes-panel">
      <div v-if="multiNode" class="composer-nodes__grid">
        <BaseField
          :label="t('serviceWizard.backendStep.entryNodeLabel')"
          :description="t('serviceWizard.backendStep.entryNodeDesc')"
          :error="errors.entry_agent_id"
          required
        >
          <BaseSelect
            v-model="draft.entry_agent_id"
            :options="entryAgentOptions"
            :placeholder="t('serviceWizard.backendStep.entryNodePlaceholder')"
            :aria-label="t('serviceWizard.backendStep.entryNodeLabel')"
            :invalid="Boolean(errors.entry_agent_id)"
            name="entry-agent"
            data-testid="wizard-entry-agent-select"
          />
        </BaseField>

        <BaseField
          :label="t('serviceWizard.backendStep.serviceNodeLabel')"
          :description="t('serviceWizard.backendStep.serviceNodeDesc')"
          :error="errors.service_agent_id"
          optional
        >
          <BaseSelect
            v-model="draft.service_agent_id"
            :options="serviceAgentOptions"
            :aria-label="t('serviceWizard.backendStep.serviceNodeLabel')"
            name="service-agent"
            data-testid="wizard-service-agent-select"
          />
        </BaseField>
      </div>

      <ServiceRoutingField
        :draft="draft"
        :errors="errors"
        :relay-listeners="relayListeners"
        :egress-profiles="egressProfiles"
        :show-advanced-options="true"
      />
    </div>
  </div>
</template>

<script setup>
import { computed, ref, useId, watch } from 'vue'
import { BaseButton, BaseCallout, BaseField, BaseSelect } from '../../base'
import { ServiceRoutingField } from '../fields'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) },
  relayListeners: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] },
  open: { type: Boolean, default: false }
})

const emit = defineEmits(['update:open'])

const { t } = useI18n()
const panelId = `composer-nodes-panel-${useId()}`
const isOpen = ref(props.open)

watch(() => props.open, (value) => { isOpen.value = value })

function setOpen(value) {
  isOpen.value = value
  emit('update:open', value)
}

const multiNode = computed(() => (props.agents || []).length > 1)

function agentName(id) {
  if (!id) return ''
  const hit = (props.agents || []).find((agent) => agent.id === id)
  return hit ? (hit.name || hit.id) : id
}

function formatAgentLabel(agent) {
  const name = agent.name || agent.id
  let state = t('serviceWizard.backendStep.nodeOnline')
  if (agent.config_blocked === 'needs_upgrade') state = t('serviceWizard.backendStep.nodeNeedsUpgrade')
  else if (agent.status !== 'online') state = t('serviceWizard.backendStep.nodeOffline')
  return `${name} (${state})`
}

const entryAgentOptions = computed(() => (
  (props.agents || []).map((agent) => ({ value: agent.id, label: formatAgentLabel(agent) }))
))

const serviceAgentOptions = computed(() => [
  { value: '', label: t('serviceWizard.backendStep.serviceNodeSameAsEntry') },
  ...entryAgentOptions.value
])

const selectedEntryAgent = computed(() => (
  (props.agents || []).find((agent) => agent.id === props.draft.entry_agent_id) || null
))

const selectedServiceAgent = computed(() => (
  (props.agents || []).find((agent) => agent.id === props.draft.service_agent_id) || null
))

const hasNeedsUpgradeNode = computed(() => (
  selectedEntryAgent.value?.config_blocked === 'needs_upgrade' ||
  selectedServiceAgent.value?.config_blocked === 'needs_upgrade'
))

const nodeError = computed(() => props.errors?.entry_agent_id || props.errors?.service_agent_id || '')

const summaryText = computed(() => {
  const entry = agentName(props.draft.entry_agent_id)
  if (!entry) return t('serviceWizard.composer.nodesNone')
  const serviceId = props.draft.service_agent_id
  const mode = props.draft.path_mode
  if (serviceId && serviceId !== props.draft.entry_agent_id) {
    return t('serviceWizard.composer.nodesViaRelay', { entry, service: agentName(serviceId) })
  }
  if (mode === 'relay' || mode === 'custom') return t('serviceWizard.composer.nodesViaCustom', { entry })
  return t('serviceWizard.composer.nodesVia', { entry })
})
</script>

<style scoped>
.composer-nodes {
  display: grid;
  gap: var(--space-3);
  min-width: 0;
}

.composer-nodes__line {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
}

.composer-nodes__icon {
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  color: var(--color-primary);
}

.composer-nodes__summary {
  flex: 1 1 auto;
  min-width: 0;
  margin: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  line-height: 1.45;
}

.composer-nodes__error {
  margin: 0;
  color: var(--color-danger);
  font-size: var(--text-xs);
}

.composer-nodes__panel {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
  padding-top: var(--space-3);
  border-top: 1px solid var(--color-border-subtle);
}

.composer-nodes__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3);
  min-width: 0;
}

@media (max-width: 640px) {
  .composer-nodes__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
