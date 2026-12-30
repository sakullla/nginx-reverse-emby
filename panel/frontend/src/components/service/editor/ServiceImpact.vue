<template>
  <div v-if="impact" class="impact" :class="{ 'impact--compact': compact }" data-testid="service-impact">
    <strong v-if="!compact">{{ t('serviceCenter.impact.title') }}</strong>
    <dl class="impact__scope">
      <template v-if="impact.affected_agents?.length">
        <dt>{{ t('serviceCenter.impact.nodes') }}</dt>
        <dd>
          <template v-for="(node, index) in affectedNodes" :key="node.id">
            <span v-if="index"> · </span>{{ node.name }}<span v-if="node.name !== node.id" class="impact__id"> ({{ node.id }})</span>
          </template>
        </dd>
      </template>
      <template v-if="impact.listener_ids?.length">
        <dt>Relay</dt>
        <dd>{{ impact.listener_ids.map(id => '#' + id).join(' · ') }}</dd>
      </template>
      <template v-if="impact.certificate_action">
        <dt>{{ t('serviceCenter.impact.certificate') }}</dt>
        <dd>{{ certAction }}</dd>
      </template>
      <template v-if="impact.retiring_entry">
        <dt>{{ t('serviceCenter.impact.retiringEntry') }}</dt>
        <dd>{{ impact.retiring_entry.entry_agent_id }} · {{ retiring }}</dd>
      </template>
    </dl>
    <span v-if="impact.affected_agents?.length === 0">{{ t('serviceCenter.impact.noDeployment') }}</span>
    <span v-if="impact.connection_impact && !compact" class="impact__warning">
      <span class="i-ph-warning" aria-hidden="true" />
      {{ t('serviceCenter.impact.connectionWarning') }}
    </span>
    <ServiceChangeList v-if="compare" :changes="changes" :compact="compact" />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { formatServiceHostPort } from '../../../api/serviceModel.js'
import { useI18n } from '../../../i18n'
import ServiceChangeList from './ServiceChangeList.vue'
import { safeChangeText, buildHumanReadableChanges, computeServiceDiff } from './serviceDiff'

const props = defineProps({
  impact: Object,
  compare: Boolean,
  compact: Boolean,
  agents: { type: Array, default: () => [] },
  egressProfiles: { type: Array, default: () => [] }
})
const affectedNodes = computed(() => {
  const names = new Map(props.agents.map(agent => [agent.id, agent.name]))
  return (props.impact?.affected_agents || []).map(id => ({ id, name: names.get(id) || id }))
})
const { t } = useI18n()
const certAction = computed(() => {
  const action = props.impact?.certificate_action
  return ['reuse', 'issue'].includes(action) ? t(`serviceCenter.impact.${action}`) : safeChangeText(action)
})
const retiring = computed(() => {
  const entry = props.impact.retiring_entry?.entry || {}
  return safeChangeText(entry.frontend_url || formatServiceHostPort(entry.listen_host, entry.listen_port))
})
const changes = computed(() => buildHumanReadableChanges(
  computeServiceDiff(props.impact?.before || {}, props.impact?.after || {}),
  { t, agents: props.agents, egressProfiles: props.egressProfiles }
))
</script>

<style scoped>
.impact {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--space-2);
  min-width: 0;
  font-size: var(--text-sm);
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.impact--compact { padding: var(--space-2) 0 0 var(--space-6); }
.impact__scope {
  display: grid;
  grid-template-columns: minmax(0, max-content) minmax(0, 1fr);
  gap: var(--space-1) var(--space-4);
  margin: 0;
}
.impact__scope:empty { display: none; }
.impact__scope dt { color: var(--color-text-secondary); }
.impact__scope dd { margin: 0; color: var(--color-text-primary); font-weight: var(--font-medium); }
.impact__id { font-family: var(--font-mono); font-size: var(--text-xs); color: var(--color-text-secondary); }
.impact__warning {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  color: var(--color-warning-text);
  background: var(--color-warning-50);
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-control);
  font-weight: var(--font-medium);
}
.impact__warning > span { font-size: 1rem; flex-shrink: 0; }
</style>
