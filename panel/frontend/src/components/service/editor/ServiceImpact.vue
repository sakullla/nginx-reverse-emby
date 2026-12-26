<template>
  <div v-if="impact" class="impact" :class="{ 'impact--compact': compact }" data-testid="service-impact">
    <strong v-if="!compact">{{ t('serviceCenter.impact.title') }}</strong>
    <dl class="impact__scope">
      <template v-if="impact.affected_agents?.length">
        <dt>{{ t('serviceCenter.impact.nodes') }}</dt>
        <dd>{{ impact.affected_agents.join(' · ') }}</dd>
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
    <template v-if="compare">
      <div v-for="row in changes" :key="row.key" class="impact__row">
        <strong>{{ row.label }}</strong>
        <div class="impact__values">
          <span>{{ row.beforeText }}</span>
          <span aria-hidden="true">→</span>
          <span>{{ row.afterText }}</span>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import { safeChangeText, buildHumanReadableChanges, computeServiceDiff } from './serviceDiff'

const props = defineProps({ impact: Object, compare: Boolean, compact: Boolean })
const { t } = useI18n()
const certAction = computed(() => {
  const action = props.impact?.certificate_action
  return ['reuse', 'issue'].includes(action) ? t(`serviceCenter.impact.${action}`) : safeChangeText(action)
})
const retiring = computed(() => {
  const entry = props.impact.retiring_entry?.entry || {}
  return safeChangeText(entry.frontend_url || [entry.listen_host, entry.listen_port].filter(Boolean).join(':'))
})
const changes = computed(() => buildHumanReadableChanges(computeServiceDiff(props.impact?.before || {}, props.impact?.after || {}), { t }))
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
.impact__scope dt, .impact__values > :first-child { color: var(--color-text-secondary); }
.impact__scope dd { margin: 0; color: var(--color-text-primary); font-weight: var(--font-medium); }
.impact__row {
  border-radius: var(--radius-control);
  background: var(--color-bg-subtle);
  padding: var(--space-2) var(--space-3);
  color: var(--color-text-primary);
}
.impact__row strong { font-size: var(--text-xs); }
.impact__values {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  gap: var(--space-2);
}
.impact__values > :last-child { font-weight: var(--font-medium); }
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
