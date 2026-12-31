<template>
  <div class="health-summary">
    <ul :id="id" class="health-hero" data-testid="health-hero" :aria-label="t('overview.health.statsAria')">
      <li v-for="stat in stats" :key="stat.key" class="health-hero__item">
        <component
          :is="stat.to ? RouterLink : (stat.action ? 'button' : 'div')"
          v-bind="stat.to ? { to: stat.to } : (stat.action ? { type: 'button', title: t('overview.health.trafficHint') } : {})"
          class="health-stat"
          :class="{ 'health-stat--static': !stat.to && !stat.action }"
          :data-testid="`health-stat-${stat.key}`"
          @click="stat.action && emit('open-traffic')"
        >
          <span class="health-stat__head">
            <span class="health-stat__label">{{ t(`overview.health.${stat.key}`) }}</span>
            <span class="health-stat__value tabular-nums">
              {{ stat.value }}<span v-if="stat.suffix" class="health-stat__suffix">{{ stat.suffix }}</span>
            </span>
          </span>
          <span v-show="expanded" class="health-stat__bar" :class="{ 'health-stat__bar--track': stat.track }" aria-hidden="true">
            <span
              v-for="part in stat.bar"
              :key="part.key"
              class="health-stat__fill"
              :class="`health-stat__fill--${part.tone}`"
              :style="{ flexGrow: part.count }"
            ></span>
          </span>
          <span v-show="expanded || stat.failed || (stat.key === 'traffic' && trafficOff)" class="health-stat__legend tabular-nums">
            <span
              v-for="part in stat.legend"
              :key="part.key"
              class="health-stat__part"
              :class="`health-stat__part--${part.tone || 'plain'}`"
              :data-part="part.key"
            >
              <StatusMark v-if="part.tone" :tone="part.tone" />
              {{ part.label }}
            </span>
          </span>
        </component>
      </li>
    </ul>
    <button class="health-summary__toggle" type="button" :aria-controls="id" :aria-expanded="expanded" data-testid="health-toggle" @click="expanded = !expanded">
      {{ t('overview.health.breakdown') }}
      <span :class="expanded ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
    </button>
  </div>
</template>

<script setup>
import { computed, ref, useId } from 'vue'
import { RouterLink } from 'vue-router'
import StatusMark from '../base/StatusMark.vue'
import { connectedAgentCount } from '../../utils/agentHelpers'
import { formatBytes, formatPercentage, quotaColorThreshold } from '../../utils/trafficStats'
import { useI18n } from '../../i18n'
import { ALL_CERTS_PATH } from './attentionItems'

const props = defineProps({
  // null = not known (loading or failed): shown as a dash.
  services: { type: Number, default: null },
  // Summary from /dashboard/attention: { total, web, port, by_status, attention }.
  serviceSummary: { type: Object, default: null },
  // Server status counts: { all, online, offline, failed, pending, upgrade }.
  nodes: { type: Object, default: null },
  certs: { type: Number, default: null },
  // Count of expiring certificates from /dashboard/attention.
  expiringCerts: { type: Number, default: 0 },
  // Bytes used in the current cycle.
  traffic: { type: Number, default: null },
  // Result of summarizeTrafficUsage(agents) for the quota bar.
  trafficSummary: { type: Object, default: null },
  // Traffic statistics are switched off on the control plane.
  trafficOff: { type: Boolean, default: false },
  // Keys (services, nodes, certs, traffic) whose data could not be loaded.
  failed: { type: Array, default: () => [] }
})

const emit = defineEmits(['open-traffic'])
const { t } = useI18n()
const id = `health-${useId()}`
const expanded = ref(false)

function known(value) {
  return typeof value === 'number' && Number.isFinite(value)
}

function countOf(value) {
  return Math.max(0, Number(value) || 0)
}

function splitUnit(formatted) {
  const match = /^(.+)(\s+\S+)$/.exec(String(formatted || ''))
  return match ? { value: match[1], suffix: match[2] } : { value: String(formatted || ''), suffix: '' }
}

// `parts` are exclusive shares of `total`; what they leave out is "other",
// never assumed to be normal. A part is named by `status`, else by its id in
// ui.status; `text` replaces the whole label.
function composition(key, total, parts, emptyKey, otherText = 'other') {
  if (!known(total)) return unknownStat(key)
  if (total === 0) return { value: '0', bar: [], legend: [{ key: 'empty', label: t(`overview.health.${emptyKey}`) }] }
  const listed = parts.filter((part) => part.count > 0)
  const rest = total - listed.reduce((sum, part) => sum + part.count, 0)
  if (rest > 0) listed.push({ key: 'other', text: otherText, tone: 'neutral', count: rest })
  return {
    value: String(total),
    bar: listed,
    legend: listed.map((part) => ({
      ...part,
      label: part.text
        ? t(`overview.health.${part.text}`, { count: part.count })
        : t('overview.health.statusCount', { count: part.count, status: part.status || t(`ui.status.${part.key}`) })
    }))
  }
}

function unknownStat(key) {
  return {
    value: t('overview.health.unknown'),
    failed: props.failed.includes(key),
    bar: [],
    legend: props.failed.includes(key) ? [{ key: 'failed', label: t('overview.health.loadFailed') }] : []
  }
}

const serviceStat = computed(() => {
  const status = props.serviceSummary?.by_status || {}
  return composition('services', props.services, [
    { key: 'active', status: t('overview.health.applied'), tone: 'neutral', count: countOf(status.active) },
    { key: 'pending', tone: 'info', count: countOf(status.pending) },
    { key: 'deleting', tone: 'info', count: countOf(status.deleting) },
    { key: 'blocked', tone: 'warning', count: countOf(status.blocked) },
    { key: 'degraded', tone: 'warning', count: countOf(status.degraded) },
    { key: 'failed', tone: 'danger', count: countOf(status.failed) },
    { key: 'disabled', tone: 'neutral', count: countOf(status.disabled) }
  ], 'servicesEmpty')
})

const nodeStat = computed(() => {
  const total = props.nodes?.all
  const stat = composition('nodes', total, [
    // Same name as in the node list's filter. Not "online": the number above
    // also counts connected nodes with sync problems.
    { key: 'synced', status: t('agents.status.synced'), tone: 'success', count: countOf(props.nodes?.online) },
    { key: 'syncing', tone: 'info', count: countOf(props.nodes?.pending) },
    { key: 'sync_failed', tone: 'warning', count: countOf(props.nodes?.failed) },
    { key: 'offline', tone: 'danger', count: countOf(props.nodes?.offline) }
  ], 'nodesEmpty')
  const online = connectedAgentCount(props.nodes)
  if (!total || !known(online)) return stat
  return { ...stat, value: String(online), suffix: ` / ${t('overview.health.nodesOnline', { total })}` }
})

// The summary counts upcoming expiries only. The rest may be valid, expired or
// never issued, so it stays neutral.
const certStat = computed(() => {
  return composition('certs', props.certs, [
    { key: 'expiring', tone: 'warning', count: Math.min(countOf(props.expiringCerts), countOf(props.certs)) }
  ], 'certsEmpty', 'certsOther')
})

const trafficStat = computed(() => {
  if (props.trafficOff) {
    return { value: t('overview.health.unknown'), bar: [], legend: [{ key: 'off', label: t('overview.health.trafficOff') }], action: false }
  }
  if (!known(props.traffic)) return unknownStat('traffic')
  const { quota = null, percent = null, limited = 0, exceeded = 0 } = props.trafficSummary || {}
  const legend = []
  if (exceeded > 0) legend.push({ key: 'exceeded', tone: 'danger', label: t('overview.health.trafficOver', { count: exceeded }) })
  legend.push(quota == null
    ? { key: 'unlimited', label: t('overview.health.trafficUnlimited') }
    : { key: 'quota', label: t('overview.health.trafficQuota', { count: limited, pct: formatPercentage(percent) }) })
  const used = Math.min(100, countOf(percent))
  const tone = quotaColorThreshold(percent)
  return {
    ...splitUnit(formatBytes(props.traffic)),
    // Without a quota there is no whole to compare with: no bar.
    track: quota != null,
    bar: quota == null || !used ? [] : [
      { key: 'used', tone: ['warning', 'danger'].includes(tone) ? tone : 'meter', count: used },
      ...(used < 100 ? [{ key: 'left', tone: 'track', count: 100 - used }] : [])
    ],
    legend,
    action: true
  }
})

const stats = computed(() => [
  { key: 'services', to: '/services', ...serviceStat.value },
  { key: 'nodes', to: '/agents', ...nodeStat.value },
  { key: 'certs', to: ALL_CERTS_PATH, ...certStat.value },
  { key: 'traffic', ...trafficStat.value }
])
</script>

<style scoped>
.health-summary {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xl);
  overflow: hidden;
}
.health-summary__toggle {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: var(--space-2);
  min-height: 2.75rem;
  padding: var(--space-2) var(--space-4);
  font: inherit;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  background: none;
  border: none;
  cursor: pointer;
}
.health-summary__toggle:hover { background: var(--color-bg-hover); color: var(--color-primary); }
.health-summary__toggle:focus-visible { outline-offset: -3px; }
.health-hero {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  min-width: 0;
  margin: 0;
  padding: 0;
  overflow: hidden;
  list-style: none;
  background: linear-gradient(var(--color-border-subtle) 0 0) padding-box, var(--color-bg-surface);
  border-inline-end: 1px solid var(--color-border-subtle);
  box-sizing: border-box;
  /* Hairlines between the cells in any column count. */
  gap: 1px;
}

.health-hero__item { display: grid; min-width: 0; }

.health-stat {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: var(--space-2);
  width: 100%;
  min-width: 0;
  padding: var(--space-3) var(--space-4);
  border: 0;
  background: var(--color-bg-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  text-decoration: none;
  cursor: pointer;
  box-sizing: border-box;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.health-stat:hover { background: var(--color-bg-hover); }
.health-stat:focus-visible { outline-offset: -3px; }
.health-stat--static { cursor: default; }
.health-stat--static:hover { background: var(--color-bg-surface); }

.health-stat__head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 0 var(--space-2);
}

.health-stat__label {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
}

.health-stat__value {
  font-size: var(--text-xl);
  font-weight: var(--font-semibold);
  letter-spacing: var(--tracking-tight);
  line-height: 1.3;
}

.health-stat__suffix {
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  font-weight: var(--font-normal);
  letter-spacing: 0;
}

.health-stat__bar {
  display: flex;
  gap: 2px;
  height: 6px;
}

.health-stat__fill {
  flex: 1 1 0;
  /* One failed service among hundreds still shows. */
  min-width: 4px;
  border-radius: var(--radius-full);
}

.health-stat__fill--success { background: var(--color-success-mark); }
.health-stat__fill--info { background: var(--color-info-mark); }
.health-stat__fill--warning { background: var(--color-warning-mark); }
.health-stat__fill--danger { background: var(--color-danger-mark); }
.health-stat__fill--neutral { background: var(--color-border-strong); }
.health-stat__fill--meter { background: var(--color-meter); }
.health-stat__fill--track { background: var(--color-meter-track); }
.health-stat__bar--track:empty { background: var(--color-meter-track); border-radius: 2px; }

.health-stat__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--space-3);
  min-height: 1.25rem;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}

.health-stat__part {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  overflow-wrap: anywhere;
}

.health-stat__part--danger { color: var(--color-danger-text); }
.health-stat__part--warning { color: var(--color-warning-text); }
.health-stat__part .status-mark { --status-mark-size: 0.5625rem; }

@container (max-width: 820px) {
  .health-summary { grid-template-columns: minmax(0, 1fr); }
  .health-hero { border-inline-end: none; border-bottom: 1px solid var(--color-border-subtle); }
}
@container (min-width: 671px) and (max-width: 1100px) {
  .health-stat__head:lang(en) { align-items: flex-start; flex-direction: column; gap: var(--space-1); }
}
@container (max-width: 670px) {
  .health-hero { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .health-stat { padding: var(--space-3); }
  .health-stat__value { font-size: var(--text-lg); }
}
@container (max-width: 310px) {
  .health-hero { grid-template-columns: minmax(0, 1fr); }
}
</style>
