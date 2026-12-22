<template>
  <section class="svc-strip" :aria-label="t('serviceCenter.healthStrip.aria')" data-testid="service-health-strip">
    <!-- 可访问性 + 传输路径摘要 -->
    <div class="svc-strip__tile" data-testid="health-tile-access">
      <div class="svc-strip__label-row">
        <span class="svc-strip__label">{{ t('serviceCenter.healthStrip.access') }}</span>
        <span v-if="transportInfo.label || transportInfo.rttMs" class="svc-strip__transport" data-testid="health-strip-transport">
          <span v-if="transportInfo.label">{{ transportInfo.label }}</span>
          <span v-if="transportInfo.rttMs" class="svc-strip__rtt">{{ transportInfo.rttMs }} ms</span>
        </span>
      </div>
      <div class="svc-strip__value">
        {{ accessDetail.title }}
      </div>
      <p
        class="svc-strip__detail"
        :class="{ 'svc-strip__detail--danger': accessDetail.tone === 'danger', 'svc-strip__detail--warning': accessDetail.tone === 'warning' }"
        :title="accessDetail.text"
        data-testid="health-access-detail"
      >
        {{ accessDetail.text }}
      </p>
    </div>

    <!-- 流量 -->
    <button
      type="button"
      class="svc-strip__tile svc-strip__tile--action"
      :disabled="!trafficStatsEnabled"
      data-testid="health-tile-traffic"
      @click="$emit('open-tab', 'activity')"
    >
      <div class="svc-strip__label-row">
        <span class="svc-strip__label">{{ t('serviceCenter.healthStrip.traffic') }}</span>
        <span v-if="trafficStatsEnabled" class="svc-strip__trend-cue">
          {{ t('serviceCenter.healthStrip.viewTrend') }}
          <span class="i-ph-caret-right" aria-hidden="true"></span>
        </span>
      </div>
      <span class="svc-strip__value svc-strip__value--metric" data-testid="health-traffic-total">
        {{ trafficText }}
      </span>
      <span class="svc-strip__detail">{{ trafficStatsEnabled ? t('serviceCenter.healthStrip.trafficCycle') : t('serviceCenter.healthStrip.trafficDisabled') }}</span>
      <svg
        v-if="sparkPoints"
        class="svc-strip__spark"
        viewBox="0 0 100 24"
        preserveAspectRatio="none"
        aria-hidden="true"
        data-testid="health-traffic-spark"
      >
        <polygon class="svc-strip__spark-area" :points="sparkAreaPoints" />
        <polyline class="svc-strip__spark-line" :points="sparkPoints" />
      </svg>
    </button>

    <!-- 需要处理 -->
    <div class="svc-strip__tile" data-testid="health-tile-attention">
      <span class="svc-strip__label">{{ t('serviceCenter.guide.next') }}</span>
      <span v-if="!attentionItems.length" class="svc-strip__value svc-strip__ok" data-testid="health-attention-none">
        <span class="i-ph-check-circle" aria-hidden="true"></span>
        {{ t('serviceCenter.healthStrip.allGood') }}
      </span>
      <ul v-else class="svc-strip__items">
        <li
          v-for="item in attentionItems.slice(0, 3)"
          :key="item.key"
          class="svc-strip__item"
          :class="`svc-strip__item--${item.tone}`"
          :data-testid="`health-attention-${item.key}`"
        >
          <span class="svc-strip__item-text" :title="item.text">{{ item.text }}</span>
          <RouterLink v-if="item.to" class="svc-strip__fix" :to="item.to">{{ item.actionLabel }}</RouterLink>
          <button
            v-else-if="item.action"
            type="button"
            class="svc-strip__fix"
            :disabled="item.action === 'retry' && retrying"
            @click="runAction(item)"
          >{{ item.actionLabel }}</button>
        </li>
        <li v-if="attentionItems.length > 3" class="svc-strip__more">
          {{ t('serviceCenter.healthStrip.more', { count: attentionItems.length - 3 }) }}
        </li>
      </ul>
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import {
  resolveServiceTrafficState,
  serviceAgentRoute,
  serviceCertificateRoute,
  serviceGuidance,
  serviceNeedsUpgradeNodes,
  serviceTransportInfo
} from '../list/servicePresenter.js'
import { useTrafficSummary, useTrafficTrend } from '../../../hooks/useTraffic.js'
import { formatBytes, normalizeTrafficTrendPoints } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'

const SPARK_DAYS = 14

const props = defineProps({
  timeContext: { type: Object, default: () => ({}) },
  service: { type: Object, required: true },
  activeTab: { type: String, default: 'overview' },
  trafficStatsEnabled: { type: Boolean, default: true },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits(['open-tab', 'retry', 'edit', 'check'])
const { t, locale } = useI18n()
const accessDetail = computed(() => serviceGuidance(props.service, t, locale.value))
const transportInfo = computed(() => serviceTransportInfo(props.service, t))

function runAction(item) {
  if (item.action === 'open') emit('open-tab', item.tab)
  else if (item.action === 'check') emit('check')
  else if (item.action === 'edit') emit('edit')
  else if (item.action === 'retry') emit('retry')
}

// ---- 流量: this cycle on the entry node, plus a lazily loaded sparkline ----

const entryAgentId = computed(() => (props.trafficStatsEnabled ? props.service?.entry_agent_id || null : null))
const summaryQuery = useTrafficSummary(entryAgentId)
const trafficState = computed(() => resolveServiceTrafficState(summaryQuery.data.value, props.service?.id, { enabled: props.trafficStatsEnabled }))
const trafficText = computed(() => {
  if (!props.trafficStatsEnabled) return '—'
  if (props.service?.traffic && Number.isFinite(Number(props.service.traffic.used_bytes))) return formatBytes(Number(props.service.traffic.used_bytes))
  if (trafficState.value.state === 'ready') return formatBytes(trafficState.value.bucket.accounted_bytes)
  if (summaryQuery.isLoading.value) return '…'
  return t('serviceCenter.traffic.noData')
})

// The sparkline is secondary: it loads after the first paint.
const sparkReady = ref(false)
let sparkTimer = null
onMounted(() => {
  sparkTimer = setTimeout(() => { sparkReady.value = true }, 400)
})
onBeforeUnmount(() => {
  if (sparkTimer) clearTimeout(sparkTimer)
})
const sparkAgent = computed(() => (sparkReady.value ? entryAgentId.value : null))
const trendParams = computed(() => ({
  granularity: 'day',
  scope_type: 'service',
  scope_id: String(props.service?.id || '')
}))
const trendQuery = useTrafficTrend(sparkAgent, trendParams)
const sparkPoints = computed(() => {
  const points = normalizeTrafficTrendPoints(trendQuery.data.value ?? [], 'both').slice(-SPARK_DAYS)
  if (points.length < 2) return ''
  const values = points.map((item) => Number(item.accounted_bytes) || 0)
  const max = Math.max(1, ...values)
  const step = 100 / (values.length - 1)
  return values.map((value, index) => `${(index * step).toFixed(1)},${(22 - (value / max) * 20).toFixed(1)}`).join(' ')
})
const sparkAreaPoints = computed(() => (sparkPoints.value ? `0,24 ${sparkPoints.value} 100,24` : ''))

// ---- 需要处理: attention items with a fix link ----

const attentionItems = computed(() => {
  const service = props.service || {}
  const items = []
  const { key, tone } = accessDetail.value
  if (['disabled', 'deleting'].includes(key)) return items
  for (const node of serviceNeedsUpgradeNodes(service)) {
    items.push({
      key: `upgrade-${node.agent_id}`,
      tone: 'warning',
      text: t('serviceCenter.healthStrip.nodeUpgrade', { node: node.name || node.agent_id }),
      to: serviceAgentRoute(service, node.agent_id),
      actionLabel: t('serviceCenter.needsUpgrade.viewGuide')
    })
  }
  const nodes = Array.isArray(service.nodes) ? service.nodes : []
  for (const node of nodes) {
    if (node?.state === 'blocked' || node?.blocked === 'needs_upgrade') continue
    if (node?.online === false || ['offline', 'missing'].includes(node?.state)) {
      items.push({
        key: `offline-${node.agent_id}`,
        tone: 'warning',
        text: t('serviceCenter.healthStrip.nodeOffline', { node: node.name || node.agent_id }),
        to: serviceAgentRoute(service, node.agent_id),
        actionLabel: t('serviceCenter.healthStrip.openNode')
      })
    } else if (node?.state === 'failed') {
      items.push({
        key: `failed-${node.agent_id}`,
        tone: 'danger',
        text: t('serviceCenter.healthStrip.nodeFailed', { node: node.name || node.agent_id, message: '' }),
        action: 'retry',
        actionLabel: t('serviceCenter.actions.retry')
      })
    }
  }
  if (key === 'certificate' || key === 'certError') {
    items.push({
      key: 'certificate', tone, text: t('serviceCenter.fields.certificate'),
      to: serviceCertificateRoute(service, props.timeContext), actionLabel: t('serviceCenter.guide.viewCert')
    })
  }
  if (service.cutover && props.activeTab !== 'overview') {
    items.push({
      key: 'cutover', tone, text: t('serviceCenter.healthStrip.cutover'),
      action: 'open', tab: 'overview',
      actionLabel: key === 'cutover' ? t('serviceCenter.actions.manageCutover') : t('serviceCenter.guide.progress')
    })
  }
  if (['backendHealth', 'backendUnknown'].includes(key)) {
    items.push({
      key: 'backend-health', tone, text: t('serviceFields.diffFields.healthCheck'),
      action: 'open', tab: 'diagnostics', actionLabel: t('serviceCenter.detail.tabs.diagnostics')
    })
  }
  if (key === 'probe') {
    items.push({
      key, tone, text: t('serviceCenter.fields.backends'),
      action: 'edit', actionLabel: t('serviceCenter.guide.editTarget')
    })
  }
  if (['probe', 'timeout', 'unknown', 'failure', 'partial', 'waiting', 'saved'].includes(key)) {
    items.push({
      key: 'diagnostics', tone, text: t('serviceCenter.detail.tabs.diagnostics'),
      action: 'check', actionLabel: t('serviceCenter.guide.checkAgain')
    })
  }
  if (key === 'unverified') {
    items.push({
      key: 'verify', tone, text: t('serviceCenter.guide.manual'),
      action: 'open', tab: 'diagnostics', actionLabel: t('serviceCenter.guide.verify')
    })
  }
  if (service.client_check?.stale) {
    items.push({ key: 'client-check', tone: 'info', text: t('serviceCenter.clientCheck.stale'), action: 'open', tab: 'diagnostics', actionLabel: t('serviceCenter.healthStrip.recheck') })
  }
  return items
})
</script>

<style scoped>
.svc-strip {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(0, 0.85fr) minmax(0, 1fr);
  min-width: 0;
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  overflow: hidden;
}

.svc-strip__tile {
  position: relative;
  display: grid;
  align-content: center;
  gap: var(--space-1-5);
  min-width: 0;
  min-height: 6.25rem;
  padding: var(--space-3-5) var(--space-4);
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
}

.svc-strip__tile + .svc-strip__tile {
  border-left: 1px solid var(--color-border-subtle);
}

.svc-strip__tile--action {
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.svc-strip__tile--action:hover:not(:disabled) {
  background: var(--color-bg-hover);
}

.svc-strip__tile--action:disabled {
  cursor: default;
}

.svc-strip__tile--action:focus-visible,
.svc-strip__fix:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-strip__label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
}

.svc-strip__label {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
}

.svc-strip__transport {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-secondary);
  font-size: var(--text-2xs);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.svc-strip__rtt {
  font-family: var(--font-mono);
  color: var(--color-text-tertiary);
}

.svc-strip__trend-cue {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  color: var(--color-text-muted);
  font-size: var(--text-2xs);
  opacity: 0.7;
  transition: color var(--duration-fast) var(--ease-default), opacity var(--duration-fast) var(--ease-default);
}

.svc-strip__tile--action:hover .svc-strip__trend-cue {
  color: var(--color-primary);
  opacity: 1;
}

.svc-strip__value {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
}

.svc-strip__value--metric {
  font-size: var(--text-xl);
  font-variant-numeric: tabular-nums;
}

.svc-strip__ok {
  color: var(--color-success-text, var(--color-success));
}

.svc-strip__detail {
  margin: 0;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.svc-strip__detail--danger {
  color: var(--color-danger-text);
}

.svc-strip__detail--warning {
  color: var(--color-warning-text);
}

.svc-strip__spark {
  width: 100%;
  max-width: 13rem;
  height: 1.5rem;
}

.svc-strip__spark-area {
  fill: var(--color-primary-subtle);
}

.svc-strip__spark-line {
  fill: none;
  stroke: var(--color-primary);
  stroke-width: 1.5;
  vector-effect: non-scaling-stroke;
}

.svc-strip__items {
  display: grid;
  gap: var(--space-1);
  margin: 0;
  padding: 0;
  list-style: none;
  min-width: 0;
}

.svc-strip__item {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  font-size: var(--text-xs);
}

.svc-strip__item::before {
  content: '';
  flex-shrink: 0;
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.svc-strip__item--warning::before {
  background: var(--color-warning);
}

.svc-strip__item--danger::before {
  background: var(--color-danger);
}

.svc-strip__item--info::before {
  background: var(--color-primary);
}

.svc-strip__item-text {
  flex: 1 1 auto;
  min-width: 0;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}

.svc-strip__fix {
  flex-shrink: 0;
  max-width: 55%;
  line-height: 1.6;
  padding: var(--space-1) 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  cursor: pointer;
}

.svc-strip__fix:hover {
  text-decoration: underline;
}

.svc-strip__more {
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
}

@media (max-width: 900px) {
  .svc-strip {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }

  .svc-strip__tile:nth-child(3) {
    grid-column: 1 / -1;
    border-left: 0;
    border-top: 1px solid var(--color-border-subtle);
  }
}

@media (max-width: 560px) {
  .svc-strip {
    grid-template-columns: minmax(0, 1fr);
  }

  .svc-strip__tile + .svc-strip__tile {
    border-left: 0;
    border-top: 1px solid var(--color-border-subtle);
  }

  .svc-strip__tile--action {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    order: 3;
    border-top: 1px solid var(--color-border-subtle);
  }

  .svc-strip__trend-cue,
  .svc-strip__spark {
    display: none;
  }

  .svc-strip__tile {
    min-height: 0;
  }
}
</style>
