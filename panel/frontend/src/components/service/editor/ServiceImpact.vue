<template>
  <div v-if="impact" class="impact" data-testid="service-impact">
    <strong>{{ en ? 'Change impact' : '变更影响' }}</strong>
    <span v-if="impact.affected_agents?.length">{{ en ? 'Nodes' : '节点' }} · {{ impact.affected_agents.join(' · ') }}</span>
    <span v-if="impact.listener_ids?.length">Relay · {{ impact.listener_ids.join(' · ') }}</span>
    <span v-if="impact.certificate_action">{{ en ? 'Certificate' : '证书' }} · {{ impact.certificate_action }}</span>
    <span v-if="!impact.affected_agents?.length">{{ en ? 'No node deployment expected.' : '预计无需下发到节点。' }}</span>
    <span v-if="impact.retiring_entry">{{ en ? 'Retiring entry' : '即将停用入口' }} · {{ impact.retiring_entry.entry_agent_id }} · {{ retiring }}</span>
    <span v-if="impact.connection_impact" class="impact__warning">{{ en ? 'Active connections may close.' : '已有连接可能中断。' }}</span>
    <template v-if="compare">
      <div v-for="row in changes" :key="row.key" class="impact__row">
        <strong>{{ row.label }}</strong>
        <div>{{ row.beforeText }} → {{ row.afterText }}</div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../../../i18n'
import { safeChangeText, buildHumanReadableChanges, computeServiceDiff } from './serviceDiff'

const props = defineProps({ impact: Object, compare: Boolean })
const { locale, t } = useI18n()
const en = computed(() => locale.value === 'en-US')
const retiring = computed(() => {
  const entry = props.impact.retiring_entry.entry
  return safeChangeText(entry.frontend_url || [entry.listen_host, entry.listen_port].filter(Boolean).join(':'))
})
const changes = computed(() => buildHumanReadableChanges(computeServiceDiff(props.impact?.before || {}, props.impact?.after || {}), { t }))
</script>

<style scoped>
.impact {
  display: grid;
  gap: var(--space-2);
  border-top: 1px solid var(--color-border);
  padding-top: var(--space-3);
  font-size: var(--text-sm);
  line-height: 1.55;
  overflow-wrap: anywhere;
}
.impact__row { color: var(--color-text-secondary); }
.impact__warning { color: var(--color-warning); font-weight: 600; }
</style>
