<template>
  <SectionCard v-if="policy" :title="t('serviceFields.diffFields.healthCheck')" data-testid="service-monitoring">
    <template #actions>
      <BaseButton size="sm" variant="secondary" @click="$emit('refresh')">{{ en ? 'Refresh' : '复查结果' }}</BaseButton>
    </template>
    <div class="monitoring">
      <strong>{{ t('serviceCenter.guide.backendCounts', counts) }}</strong>
      <span>{{ health?.agent_id || '—' }} · {{ policy.interval_seconds }}s {{ en ? 'interval' : '间隔' }} · {{ policy.timeout_seconds }}s {{ en ? 'timeout' : '超时' }}</span>
      <span>{{ en ? 'Failure threshold' : '失败阈值' }} {{ policy.failures }} · {{ en ? 'Recovery threshold' : '恢复阈值' }} {{ policy.recoveries }} · {{ policy.isolate ? t('serviceFields.diffFields.isolate') : (en ? 'Monitor only' : '仅监测') }}</span>
      <span v-if="service.kind === 'web'">{{ policy.path || '/' }} · HTTP {{ policy.expected_status || '200–399' }}</span>
      <span v-else-if="service.entry?.protocol === 'tcp_udp'">{{ en ? 'TCP only. UDP is unchanged.' : '仅检查 TCP，UDP 流量保持不变。' }}</span>
      <span v-if="!health?.targets?.length">{{ en ? 'Waiting for observations.' : '等待节点上报。' }}</span>
      <article v-for="target in health?.targets" :key="target.backend">
        <div class="monitoring__line">
          <BaseBadge :tone="tone(target)">{{ label(target.stale ? 'unknown' : target.state) }}</BaseBadge>
          <BaseBadge v-if="target.isolated" tone="warning">{{ en ? 'Isolated' : '已隔离' }}</BaseBadge>
          <strong>#{{ target.backend + 1 }} · {{ address(target.backend) }}</strong>
        </div>
        <span>{{ result(target) }}</span>
        <span>{{ en ? 'State since' : '状态变更' }} · {{ date(target.changed_at) }}</span>
        <span>{{ en ? 'Last success' : '最近成功' }} · {{ date(target.last_success) }}</span>
        <span>{{ en ? 'Last failure' : '最近失败' }} · {{ date(target.last_failure) }}</span>
        <span v-if="hasTime(target.started_at)">{{ en ? 'Incident started' : '异常开始' }} · {{ date(target.started_at) }}</span>
        <span v-if="hasTime(target.recovered_at)">{{ en ? 'Recovered' : '恢复时间' }} · {{ date(target.recovered_at) }}</span>
        <span v-if="target.event_id">{{ en ? 'Event' : '事件' }} · {{ target.event_id }}</span>
        <details v-if="target.timeline?.length">
          <summary>{{ en ? 'Check timeline' : '检查时间线' }} · {{ target.timeline.length }}</summary>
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
  const labels = {
    healthy: ['正常', 'Healthy'], unhealthy: ['异常', 'Unhealthy'], unknown: ['未知', 'Unknown'],
    timeout: ['超时', 'Timeout'], network_error: ['连接失败', 'Connection failed'], unexpected_status: ['非预期状态', 'Unexpected status'],
    offline: ['节点离线', 'Offline node'], stale: ['结果已过期', 'Stale result'], unsupported: ['需升级节点', 'Upgrade required'],
    pending: ['等待上报', 'Awaiting observation'], disabled: ['已停用', 'Disabled']
  }
  return labels[key]?.[en.value ? 1 : 0] || key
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
