<template>
  <SectionCard v-if="policy" :title="t('serviceFields.diffFields.healthCheck')" data-testid="service-monitoring">
    <template #actions>
      <BaseButton size="sm" variant="secondary" @click="$emit('refresh')">{{ t('serviceCenter.monitoring.refresh') }}</BaseButton>
    </template>
    <div class="monitoring">
      <strong>{{ t('serviceCenter.guide.backendCounts', counts) }}</strong>
      <span>{{ health?.agent_id || '—' }} · {{ t('serviceCenter.monitoring.intervalUnit', { seconds: policy.interval_seconds }) }} · {{ t('serviceCenter.monitoring.timeoutUnit', { seconds: policy.timeout_seconds }) }}</span>
      <span>{{ t('serviceCenter.monitoring.thresholds', { failures: policy.failures, recoveries: policy.recoveries }) }} · {{ policy.isolate ? t('serviceFields.diffFields.isolate') : t('serviceCenter.monitoring.monitorOnly') }}</span>
      <span v-if="service.kind === 'web'">{{ policy.path || '/' }} · HTTP {{ policy.expected_status || '200–399' }}</span>
      <span v-else-if="service.entry?.protocol === 'tcp_udp'">{{ t('serviceCenter.monitoring.tcpOnlyNotice') }}</span>
      <span v-if="!health?.targets?.length">{{ t('serviceCenter.monitoring.waiting') }}</span>
      <article v-for="target in health?.targets" :key="target.backend">
        <div class="monitoring__line">
          <BaseBadge :tone="tone(target)">{{ label(target.stale ? 'unknown' : target.state) }}</BaseBadge>
          <BaseBadge v-if="target.isolated" tone="warning">{{ t('serviceCenter.monitoring.isolatedBadge') }}</BaseBadge>
          <strong>#{{ target.backend + 1 }} · {{ address(target.backend) }}</strong>
        </div>
        <span>{{ result(target) }}</span>
        <span>{{ t('serviceCenter.monitoring.stateSince') }} · {{ date(target.changed_at) }}</span>
        <span>{{ t('serviceCenter.monitoring.lastSuccess') }} · {{ date(target.last_success) }}</span>
        <span>{{ t('serviceCenter.monitoring.lastFailure') }} · {{ date(target.last_failure) }}</span>
        <span v-if="hasTime(target.started_at)">{{ t('serviceCenter.monitoring.incidentStarted') }} · {{ date(target.started_at) }}</span>
        <span v-if="hasTime(target.recovered_at)">{{ t('serviceCenter.monitoring.recoveredAt') }} · {{ date(target.recovered_at) }}</span>
        <span v-if="target.event_id">{{ t('serviceCenter.monitoring.eventId') }} · {{ target.event_id }}</span>
        <details v-if="target.timeline?.length">
          <summary>{{ t('serviceCenter.monitoring.timelineSummary', { count: target.timeline.length }) }}</summary>
          <div v-for="sample in target.timeline" :key="sample.checked_at">{{ label(sample.state) }} · {{ result(sample) }}</div>
        </details>
      </article>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed } from 'vue'
import { BaseBadge, BaseButton, SectionCard } from '../../base'
import { useI18n } from '../../../i18n'
import { serviceBackendCounts } from './serviceHealth'
import { safeChangeText } from '../editor/serviceDiff'

const props = defineProps({ service: { type: Object, required: true } })
defineEmits(['refresh'])
const { t, isEnglish: en } = useI18n()
const policy = computed(() => props.service.options?.health_check)
const health = computed(() => props.service.health)
const counts = computed(() => serviceBackendCounts(props.service))
const tone = target => target.stale ? 'neutral' : ({ healthy: 'success', unhealthy: 'danger' })[target.state] || 'neutral'
const hasTime = iso => iso && !iso.startsWith('0001-')
const date = iso => hasTime(iso) ? new Date(iso).toLocaleString(en.value ? 'en-US' : 'zh-CN') : '—'

function label(key) {
  if (!key) return ''
  const path = `serviceCenter.monitoring.states.${key}`
  const translated = t(path)
  return translated === path ? key : translated
}
function result(item) {
  return [date(item.checked_at), item.latency_ms != null && item.checked_at && !item.checked_at.startsWith('0001-') && item.latency_ms + ' ms',
    item.status_code && 'HTTP ' + item.status_code, label(item.reason || (item.stale ? 'stale' : ''))].filter(Boolean).join(' · ')
}
function address(index) {
  const backend = props.service.backends[index]
  if (!backend) return '—'
  if (backend.url) return safeChangeText(backend.url)
  const host = backend.host?.includes(':') ? '[' + backend.host.replace(/^\[|\]$/g, '') + ']' : backend.host
  return [host, backend.port].join(':')
}
</script>

<style scoped>
.monitoring, .monitoring article { display: grid; gap: var(--space-2); min-width: 0; overflow-wrap: anywhere; line-height: 1.5; font-size: var(--text-sm); }
.monitoring article { border-top: 1px solid var(--color-border); padding-top: var(--space-3); }
.monitoring span { color: var(--color-text-secondary); }
.monitoring summary { cursor: pointer; color: var(--color-primary); padding-block: var(--space-2); }
.monitoring__line { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); }
</style>
