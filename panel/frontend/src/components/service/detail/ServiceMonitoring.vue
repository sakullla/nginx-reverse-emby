<template>
  <SectionCard
    v-if="policy"
    ref="card"
    class="monitoring"
    :title="t('serviceFields.diffFields.healthCheck')"
    heading-tag="h3"
    data-testid="service-monitoring"
    tabindex="-1"
  >
    <!-- Healthy backends fit in the heading; their reports open on demand. -->
    <template #title>
      {{ t('serviceFields.diffFields.healthCheck') }}
      <span class="monitoring__counts" data-testid="monitoring-counts">{{ countsText }}</span>
    </template>
    <template #actions>
      <BaseButton
        size="sm"
        variant="ghost"
        :aria-expanded="policyOpen"
        :aria-controls="policyId"
        data-testid="monitoring-policy-toggle"
        @click="policyOpen = !policyOpen"
      >
        {{ t('serviceCenter.monitoring.details') }}
        <span :class="policyOpen ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </BaseButton>
      <BaseButton
        size="sm"
        variant="ghost"
        :loading="refreshing"
        :title="t('serviceCenter.monitoring.refresh')"
        :aria-label="t('serviceCenter.monitoring.refresh')"
        data-testid="monitoring-refresh"
        @click="$emit('refresh')"
      >
        <span v-if="!refreshing" class="i-ph-arrow-clockwise" aria-hidden="true"></span>
      </BaseButton>
    </template>

    <div v-show="policyOpen" :id="policyId" class="monitoring__summary">
      <span v-if="health?.agent_id" class="monitoring__agent">
        {{ serviceNodeName(service, health.agent_id) }}
      </span>
      <span v-if="policy.interval_seconds">{{ t('serviceCenter.monitoring.intervalUnit', { seconds: policy.interval_seconds }) }}</span>
      <span v-if="policy.timeout_seconds">{{ t('serviceCenter.monitoring.timeoutUnit', { seconds: policy.timeout_seconds }) }}</span>
      <span v-if="policy.failures && policy.recoveries">{{ t('serviceCenter.monitoring.thresholds', { failures: policy.failures, recoveries: policy.recoveries }) }}</span>
      <span>{{ policy.isolate ? t('serviceFields.diffFields.isolate') : t('serviceCenter.monitoring.monitorOnly') }}</span>
      <code v-if="service.kind === 'web'">{{ safeChangeText(policy.path || '/') }} · HTTP {{ policy.expected_status || '200–399' }}</code>
      <span v-else-if="service.entry?.protocol === 'tcp_udp'">{{ t('serviceCenter.monitoring.tcpOnlyNotice') }}</span>
    </div>

    <p v-if="!targets.length" class="monitoring__waiting" role="status">
      {{ t('serviceCenter.monitoring.waiting') }}
    </p>
    <div v-else v-show="policyOpen || targets.some(needsAttention)" class="monitoring__targets">
      <details
        v-for="target in targets"
        :key="`${service.id}:${target.backend}`"
        class="monitoring__target"
        :data-backend="target.backend"
        :data-attention="needsAttention(target) || undefined"
      >
        <summary>
          <span class="monitoring__identity">
            <span class="monitoring__index">#{{ Number(target.backend) + 1 }}</span>
            <code>{{ serviceBackendLabel(service.backends?.[target.backend], t) || '—' }}</code>
          </span>
          <span class="monitoring__state">
            <span :data-tone="tone(target)"><StatusMark :tone="tone(target)" />{{ thresholdWarning(target) ? t('serviceCenter.topology.hops.backendWarning') : label(target.stale ? 'unknown' : target.state) }}</span>
            <span v-if="!target.stale && target.isolated" data-tone="warning"><StatusMark tone="warning" />{{ t('serviceCenter.monitoring.isolatedBadge') }}</span>
          </span>
          <span class="monitoring__result">
            <span v-if="target.stale || target.reason" :class="{ 'monitoring__error': !target.stale && target.state === 'unhealthy' }">
              {{ label(target.stale ? 'stale' : target.reason) }}
            </span>
            <span v-if="target.status_code">HTTP {{ target.status_code }}</span>
            <span v-if="hasLatency(target)">{{ target.latency_ms }} ms</span>
            <time v-if="hasTime(target.checked_at)" :datetime="target.checked_at">{{ date(target.checked_at) }}</time>
          </span>
          <span class="monitoring__expand i-ph-caret-down" aria-hidden="true"></span>
        </summary>

        <div class="monitoring__report">
          <dl class="monitoring__facts">
            <div v-for="item in facts(target)" :key="item.label">
              <dt>{{ item.label }}</dt>
              <dd>{{ item.value }}</dd>
            </div>
            <div v-if="target.event_id">
              <dt>{{ t('serviceCenter.monitoring.eventId') }}</dt>
              <dd><CopyField inline wrap :label="t('serviceCenter.monitoring.eventId')" :value="target.event_id" /></dd>
            </div>
          </dl>
          <template v-if="target.timeline?.length">
            <h4>{{ t('serviceCenter.monitoring.timelineSummary', { count: target.timeline.length }) }}</h4>
            <ol>
              <li v-for="(sample, index) in target.timeline" :key="index">
                <time v-if="hasTime(sample.checked_at)" :datetime="sample.checked_at">{{ date(sample.checked_at) }}</time>
                <span :data-tone="tone(sample)"><StatusMark :tone="tone(sample)" />{{ label(sample.stale ? 'unknown' : sample.state) }}</span>
                <span v-if="hasLatency(sample)">{{ sample.latency_ms }} ms</span>
                <span v-if="sample.status_code">HTTP {{ sample.status_code }}</span>
                <span v-if="sample.stale || sample.reason">{{ label(sample.stale ? 'stale' : sample.reason) }}</span>
              </li>
            </ol>
          </template>
        </div>
      </details>
    </div>
  </SectionCard>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { BaseButton, CopyField, SectionCard, StatusMark } from '../../base'
import { useI18n } from '../../../i18n'
import { serviceMonitorTargets, unexpectedServerError } from '../../../api/serviceModel.js'
import { serviceBackendCounts } from './serviceHealth'
import { safeChangeText } from '../editor/serviceDiff'
import { formatServiceTimestamp, serviceBackendLabel, serviceNodeName } from '../list/servicePresenter'

const props = defineProps({
  service: { type: Object, required: true },
  refreshing: Boolean
})
defineEmits(['refresh'])
const { t, locale } = useI18n()
const card = ref(null)
const policyId = useId()
const policyOpen = ref(false)
const policy = computed(() => props.service.options?.health_check)
const health = computed(() => props.service.health)
// Preserve backend IDs and the source order for results of equal urgency.
function priority(target) {
  if (target.stale) return 1
  if (target.isolated || target.state === 'unhealthy' || unexpectedServerError(target)) return 0
  return target.state === 'healthy' ? 2 : 1
}
const targets = computed(() => {
  return [...serviceMonitorTargets(props.service).values()].sort((a, b) => priority(a) - priority(b))
})
// Only the counts that say something: failed, unknown, then healthy.
const countsText = computed(() => {
  const { healthy, failed, unknown } = serviceBackendCounts(props.service)
  const warnings = targets.value.filter(thresholdWarning)
  if (warnings.length) return t('serviceCenter.guide.backendWarning', { count: warnings.length, total: targets.value.length }) +
    (failed ? ' · ' + t('serviceCenter.guide.failedCount', { count: failed }) : '')
  return [['failedCount', failed], ['unknownCount', unknown], ['healthyCount', healthy]]
    .filter(([, count]) => count > 0)
    .map(([key, count]) => t(`serviceCenter.guide.${key}`, { count }))
    .join(' · ')
})
const thresholdWarning = target => unexpectedServerError(target) && target.state !== 'unhealthy'
const tone = target => target.stale ? 'neutral' : thresholdWarning(target) ? 'warning' : ({ healthy: 'success', unhealthy: 'danger' })[target.state] || 'neutral'
const needsAttention = target => priority(target) < 2
const hasTime = iso => typeof iso === 'string' && !iso.startsWith('0001-') && Number.isFinite(Date.parse(iso))
const date = iso => hasTime(iso) ? formatServiceTimestamp(iso, locale.value) : '—'
const hasLatency = sample => sample.latency_ms != null && hasTime(sample.checked_at)

function label(key) {
  if (!key) return t('serviceCenter.monitoring.states.unknown')
  const path = `serviceCenter.monitoring.states.${key}`
  const translated = t(path)
  return translated === path ? key : translated
}

function facts(target) {
  const fields = [
    ['stateSince', target.changed_at],
    ['lastSuccess', target.last_success],
    ['lastFailure', target.last_failure]
  ]
  if (hasTime(target.started_at)) fields.push(['incidentStarted', target.started_at])
  if (hasTime(target.recovered_at)) fields.push(['recoveredAt', target.recovered_at])
  return fields.map(([key, timestamp]) => ({ label: t(`serviceCenter.monitoring.${key}`), value: date(timestamp) }))
}

// The overview shortcut lands on the first affected backend, keeping
// the user's other expanded reports open.
function focusReport() {
  const root = card.value?.$el
  if (!root) return
  const issue = root.querySelector('details[data-attention]')
  if (issue) issue.open = true
  const destination = issue?.querySelector('summary') || root
  destination.focus({ preventScroll: true })
  destination.scrollIntoView?.({ block: 'start' })
}

defineExpose({ focusReport })
</script>

<style scoped>
.monitoring {
  container: monitoring / inline-size;
  overflow-wrap: break-word;
  word-break: normal;
  font-size: var(--text-sm);
  line-height: 1.5;
  font-variant-numeric: tabular-nums;
}

.monitoring :deep(.section-block__header) { align-items: center; flex-wrap: nowrap; }
.monitoring :deep(.section-block__actions) { flex-wrap: nowrap; gap: 0; margin-inline-end: calc(-1 * var(--space-2-5)); }

.monitoring__summary,
.monitoring__agent,
.monitoring__state,
.monitoring__result,
.monitoring__report li,
.monitoring__identity {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1) var(--space-2);
  align-items: center;
  min-width: 0;
}

.monitoring__counts {
  margin-inline-start: var(--space-2);
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-normal);
  letter-spacing: 0;
}

.monitoring__summary {
  gap: var(--space-1) var(--space-4);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.monitoring__state {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-secondary);
}
.monitoring [data-tone="warning"] { color: var(--color-warning-text); --tone-bg: var(--color-warning-soft); }
.monitoring [data-tone="success"] { color: var(--color-success-text); --tone-bg: var(--color-success-soft); }
.monitoring [data-tone="danger"] { color: var(--color-danger-text); --tone-bg: var(--color-danger-soft); }

.monitoring :deep(.status-mark) { --status-mark-size: 0.625rem; margin-inline-end: var(--space-1); }

.monitoring__state > [data-tone] {
  background: var(--tone-bg, var(--color-bg-subtle));
  padding: 2px var(--space-1-5);
  border-radius: var(--radius-sm);
  font-weight: var(--font-semibold);
}

.monitoring code { font-family: var(--font-mono); font-size: var(--text-xs); text-wrap: balance; }
.monitoring__waiting { margin: 0; color: var(--color-text-secondary); }

.monitoring__targets { margin-block: calc(-1 * var(--space-2)); }
.monitoring__target { border-top: 1px solid var(--color-border-subtle); }

.monitoring summary {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: var(--space-1-5) var(--space-3);
  align-items: center;
  padding-block: var(--space-3);
  border-radius: var(--radius-sm);
  list-style: none;
  cursor: pointer;
}

.monitoring summary::-webkit-details-marker { display: none; }
.monitoring__identity { flex-wrap: nowrap; font-weight: var(--font-semibold); }
.monitoring__index { flex-shrink: 0; color: var(--color-text-tertiary); }
.monitoring__result { color: var(--color-text-secondary); font-size: var(--text-xs); }
.monitoring__error { color: var(--color-danger-text); }
.monitoring__expand {
  grid-column: 2;
  grid-row: 1 / 4;
  color: var(--color-text-secondary);
  width: 1rem;
  height: 1rem;
  transition: transform var(--duration-fast) var(--ease-default);
}
.monitoring__target[open] .monitoring__expand { transform: rotate(180deg); }
.monitoring summary:hover .monitoring__identity,
.monitoring summary:hover .monitoring__expand { color: var(--color-primary); }

.monitoring__report {
  margin-bottom: var(--space-3);
  padding: var(--space-3);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.monitoring__facts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 11rem), 1fr));
  gap: var(--space-2) var(--space-4);
  margin: 0;
}
.monitoring__facts > div { min-width: 0; }
.monitoring__facts dt { font-size: var(--text-xs); color: var(--color-text-tertiary); }
.monitoring__facts dd { margin: 0; }
.monitoring__facts :deep(.copy-field__value) { white-space: normal; }
.monitoring__report h4 {
  margin: var(--space-3) 0 var(--space-1);
  font-size: var(--text-sm);
}
.monitoring__report ol { list-style: none; margin: 0; padding: 0; }
.monitoring__report li { padding-block: var(--space-1); color: var(--color-text-secondary); }
.monitoring__report li + li { border-top: 1px solid var(--color-border-subtle); }

@container monitoring (width < 28rem) {
  .monitoring :deep(.section-block__header) { flex-wrap: wrap; gap: var(--space-1); }
  .monitoring :deep(.section-block__actions) { margin-inline: calc(-1 * var(--space-2-5)); }
  .monitoring__counts { display: block; margin: var(--space-1) 0 0; }
}

@container monitoring (max-width: 33rem) {
  .monitoring__state { gap: var(--space-2); }
  .monitoring__report li { font-size: var(--text-xs); }
}

@container monitoring (min-width: 33rem) {
  .monitoring summary { grid-template-columns: minmax(0, 1fr) auto auto; }
  .monitoring__result { grid-column: 1 / 3; }
  .monitoring__expand { grid-column: 3; grid-row: 1 / 3; }
}

@container monitoring (min-width: 54rem) {
  .monitoring summary { grid-template-columns: minmax(0, 1fr) 10.5rem minmax(18rem, 42%) auto; }
  .monitoring__result { grid-column: auto; justify-content: end; column-gap: var(--space-3); }
  .monitoring__expand { grid-column: 4; grid-row: 1; }
  .monitoring__report li { column-gap: var(--space-4); }
}
</style>
