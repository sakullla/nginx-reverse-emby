<template>
  <div class="wiz-step" data-testid="wizard-step-backend">
    <div class="wiz-step__intro">
      <h2 class="wiz-step__title">{{ t('serviceWizard.backendStep.heading') }}</h2>
      <p class="wiz-step__subtitle">{{ t('serviceWizard.backendStep.subtitle') }}</p>
    </div>

    <PortAccessModeCards
      v-if="draft.kind === 'port'"
      :draft="draft"
      :error="errors['entry.listen_mode']"
    />

    <div class="wiz-grid-2">
      <BaseField
        :label="t('serviceWizard.backendStep.entryNodeLabel')"
        :description="t('serviceWizard.backendStep.entryNodeDesc')"
        :error="errors.entry_agent_id"
        :learn-more-href="SERVICE_DOC_LINKS.agents"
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
        :learn-more-href="SERVICE_DOC_LINKS.relay"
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

    <BaseCallout
      v-if="draft.kind === 'port' && draft.listen_mode === 'proxy'"
      tone="info"
      :title="t('serviceWizard.backendStep.proxyNoBackendTitle')"
      data-testid="wizard-proxy-no-backend"
    >
      {{ t('serviceWizard.backendStep.proxyNoBackendBody') }}
    </BaseCallout>

    <template v-else>
      <ServiceBackendsField
        :draft="draft"
        :errors="errors"
        :allow-multiple="true"
        :show-mode-switch="false"
        :show-load-balancing="false"
      />

      <BaseCallout
        tone="info"
        compact
        :title="t('serviceWizard.backendStep.localhostNoticeTitle')"
      >
        {{ t('serviceWizard.backendStep.localhostNoticeBody') }}
      </BaseCallout>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { BaseCallout, BaseField, BaseSelect } from '../../base'
import { ServiceBackendsField } from '../fields'
import PortAccessModeCards from './PortAccessModeCards.vue'
import { SERVICE_DOC_LINKS } from '../../../constants/docLinks'
import { useI18n } from '../../../i18n'

const props = defineProps({
  draft: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  errors: { type: Object, default: () => ({}) }
})

const { t } = useI18n()

function formatAgentLabel(agent) {
  const parts = [agent.name || agent.id]
  if (agent.config_blocked === 'needs_upgrade') parts.push(t('serviceWizard.backendStep.nodeNeedsUpgrade'))
  else if (agent.status !== 'online') parts.push(t('serviceWizard.backendStep.nodeOffline'))
  else parts.push(t('serviceWizard.backendStep.nodeOnline'))
  return `${parts[0]} (${parts.slice(1).join(', ')})`
}

const entryAgentOptions = computed(() => (
  (props.agents || []).map((agent) => ({
    value: agent.id,
    label: formatAgentLabel(agent)
  }))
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
</script>

<style scoped>
.wiz-step {
  display: grid;
  gap: var(--space-4);
  min-width: 0;
}

.wiz-step__intro {
  display: grid;
  gap: var(--space-1);
}

.wiz-step__title {
  margin: 0;
  font-size: var(--text-lg);
  font-weight: var(--font-semibold);
  color: var(--color-text-primary);
}

.wiz-step__subtitle {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-tertiary);
}

.wiz-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-3-5);
  min-width: 0;
}

@media (max-width: 640px) {
  .wiz-grid-2 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
