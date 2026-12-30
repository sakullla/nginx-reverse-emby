<template>
  <ul
    class="health-hero"
    :class="{ 'health-hero--three': stats.length === 3 }"
    data-testid="health-hero"
    :aria-label="t('overview.health.statsAria')"
  >
    <li v-for="stat in stats" :key="stat.key" class="health-hero__item">
      <component
        :is="stat.to ? RouterLink : 'button'"
        v-bind="stat.to ? { to: stat.to } : { type: 'button' }"
        class="health-stat"
        :class="`health-stat--${stat.key}`"
        :data-tone="stat.tone || undefined"
        :title="stat.hint || undefined"
        :data-testid="`health-stat-${stat.key}`"
        @click="stat.to || emit('open-traffic')"
      >
        <span class="health-stat__label">
          <span :class="icons[stat.key]" class="health-stat__icon" aria-hidden="true"></span>
          <span class="health-stat__label-text">{{ stat.label }}</span>
          <span
            v-if="!stat.badge"
            class="health-stat__dot"
            :class="`health-stat__dot--${stat.dotTone}`"
            aria-hidden="true"
          ></span>
          <span
            v-else
            class="health-stat__badge tabular-nums"
            :class="`health-stat__badge--${stat.badgeTone}`"
            data-testid="health-badge"
          >
            <span class="health-stat__dot" :class="`health-stat__dot--${stat.dotTone}`" aria-hidden="true"></span>
            {{ stat.badge }}
          </span>
        </span>

        <span class="health-stat__value tabular-nums">
          {{ stat.value }}<span v-if="stat.valueSuffix" class="health-stat__value-suffix">{{ stat.valueSuffix }}</span>
        </span>

        <span class="health-stat__meta tabular-nums">
          <template v-for="(part, index) in stat.metaParts" :key="index">
            <span v-if="index > 0" class="health-stat__meta-sep" aria-hidden="true">·</span>
            <span class="health-stat__meta-part">{{ part }}</span>
          </template>
        </span>

        <span class="health-stat__bar" :class="{ 'health-stat__bar--none': !stat.segments.length }" aria-hidden="true">
          <span
            v-for="segment in stat.segments"
            :key="segment.tone"
            class="health-stat__bar-fill"
            :class="`health-stat__bar-fill--${segment.tone}`"
            :style="{ width: `${segment.width}%` }"
          ></span>
        </span>
        <span v-if="stat.srHint" class="visually-hidden">{{ stat.srHint }}</span>
      </component>
    </li>
  </ul>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { attentionServiceCount } from './attentionItems'
import { connectedAgentCount } from '../../utils/agentHelpers'
import { formatBytes, formatPercentage, quotaColorThreshold } from '../../utils/trafficStats'
import { useI18n } from '../../i18n'

const icons = {
  services: 'i-ph-stack-duotone',
  nodes: 'i-ph-hard-drives-duotone',
  certs: 'i-ph-shield-check-duotone',
  traffic: 'i-ph-chart-bar-duotone'
}

const props = defineProps({
  // null = not known (loading or failed): shown as a dash.
  services: { type: Number, default: null },
  // Optional summary from /dashboard/attention: { total, web, port, by_status, attention }.
  serviceSummary: { type: Object, default: null },
  // Server status counts: { all, online, offline, failed, pending, upgrade }.
  nodes: { type: Object, default: null },
  certs: { type: Number, default: null },
  // Count of expiring certificates from /dashboard/attention.
  expiringCerts: { type: Number, default: 0 },
  expiringItems: { type: Array, default: () => [] },
  // Bytes used in the current cycle; the card is omitted without `showTraffic`.
  traffic: { type: Number, default: null },
  // Optional result of summarizeTrafficUsage(agents) for quota progress & alerts.
  trafficSummary: { type: Object, default: null },
  showTraffic: { type: Boolean, default: false }
})

const emit = defineEmits(['open-traffic'])
const { t, locale } = useI18n()

const nextExpiry = computed(() => {
  let first = Infinity
  for (const item of props.expiringItems || []) {
    const date = Date.parse(item?.not_after)
    if (date < first) first = date
  }
  if (!Number.isFinite(first)) return ''
  return new Date(first).toLocaleDateString(locale.value, { month: 'short', day: 'numeric' })
})

function known(value) {
  return typeof value === 'number' && Number.isFinite(value)
}

function splitUnit(formatted) {
  const match = /^(.+)(\s+\S+)$/.exec(String(formatted || ''))
  return match ? { value: match[1], suffix: match[2] } : { value: String(formatted || ''), suffix: '' }
}

function clampPercent(value) {
  if (!Number.isFinite(value)) return 0
  return Math.max(0, Math.min(100, Math.round(value)))
}

// Shares of a whole. A problem share never drops below a visible sliver, so
// one failed service among hundreds still shows.
function shares(total, parts) {
  if (!(total > 0)) return []
  const issues = parts.filter((part) => part.tone !== 'success' && part.count > 0)
    .map((part) => ({ tone: part.tone, width: Math.max(2, clampPercent((part.count / total) * 100)) }))
  const rest = Math.max(0, 100 - issues.reduce((sum, part) => sum + part.width, 0))
  const healthy = parts.some((part) => part.tone === 'success' && part.count > 0)
  return [...(healthy && rest ? [{ tone: 'success', width: rest }] : []), ...issues]
}

const stats = computed(() => {
  const unknown = t('overview.health.unknown')

  // ---- 1. Services KPI ----
  const servicesKnown = known(props.services)
  const byStatus = props.serviceSummary?.by_status || {}
  const serviceIssues = attentionServiceCount(props.serviceSummary)
  // Disabled, pending and deleting services are neither running nor failed.
  // Older summaries can omit the active bucket.
  const inactive = ['disabled', 'pending', 'deleting', 'deleted']
    .reduce((sum, key) => sum + (Number(byStatus[key]) || 0), 0)
  const serviceHealthy = servicesKnown
    ? Math.max(0, byStatus.active ?? (props.services - serviceIssues - inactive))
    : 0
  const otherServices = Math.max(0, props.services - serviceHealthy - serviceIssues)
  const serviceTone = servicesKnown && serviceIssues > 0
    ? ((Number(byStatus.failed) || 0) > 0 || serviceHealthy === 0 ? 'danger' : 'warning')
    : ''
  const serviceDotTone = serviceTone || (serviceHealthy > 0 ? 'success' : 'neutral')
  const serviceBadge = servicesKnown && serviceIssues > 0
    ? t('overview.health.servicesIssuesBadge', { count: serviceIssues }, serviceIssues)
    : ''
  const serviceMetaParts = []
  if (servicesKnown) {
    if (props.services === 0) {
      serviceMetaParts.push(t('overview.health.servicesEmpty'))
    } else if (serviceIssues > 0 || otherServices > 0) {
      serviceMetaParts.push(t('overview.health.servicesHealthyCount', { count: serviceHealthy }))
    } else if (known(props.serviceSummary?.web) || known(props.serviceSummary?.port)) {
      serviceMetaParts.push(t('overview.health.servicesSplit', {
        web: Number(props.serviceSummary?.web) || 0,
        port: Number(props.serviceSummary?.port) || 0
      }))
    } else {
      serviceMetaParts.push(t('overview.health.servicesHealthy'))
    }
  }
  const serviceFailed = Math.min(serviceIssues, Number(byStatus.failed) || 0)
  const serviceSegments = servicesKnown
    ? shares(props.services, [
        { tone: 'success', count: serviceHealthy },
        { tone: 'neutral', count: otherServices },
        { tone: 'warning', count: serviceIssues - serviceFailed },
        { tone: 'danger', count: serviceFailed }
      ])
    : []

  // ---- 2. Nodes KPI ----
  const total = props.nodes?.all
  const online = connectedAgentCount(props.nodes)
  const offline = Number(props.nodes?.offline) || 0
  const failed = Number(props.nodes?.failed) || 0
  const pending = Number(props.nodes?.pending) || 0
  const upgrade = Number(props.nodes?.upgrade) || 0
  const nodesKnown = known(total) && known(online)
  const nodeTone = nodesKnown && offline > 0
    ? (online === 0 && total > 0 ? 'danger' : 'warning')
    : (nodesKnown && (failed > 0 || upgrade > 0) ? 'warning' : '')
  const nodeDotTone = nodeTone || (nodesKnown && total > 0 ? 'success' : 'neutral')
  const syncingHint = pending > 0 ? t('overview.health.syncing', { count: pending }, pending) : ''

  let nodeBadge = ''
  let nodeBadgeTone = nodeTone || 'warning'
  const nodeMetaParts = []
  if (nodesKnown) {
    if (total === 0) {
      nodeMetaParts.push(t('overview.health.nodesEmpty'))
    } else if (offline > 0) {
      nodeBadge = t('overview.health.nodesOffline', { count: offline })
      nodeBadgeTone = online === 0 ? 'danger' : 'warning'
      if (failed > 0) nodeMetaParts.push(t('overview.health.nodesFailed', { count: failed }))
      if (upgrade > 0) nodeMetaParts.push(t('overview.health.nodesUpgrade', { count: upgrade }))
      if (!nodeMetaParts.length) {
        nodeMetaParts.push(syncingHint || t('overview.health.nodesOnlineCount', { count: online }))
      }
    } else if (failed > 0) {
      nodeBadge = t('overview.health.nodesFailed', { count: failed })
      nodeBadgeTone = 'warning'
      if (upgrade > 0) nodeMetaParts.push(t('overview.health.nodesUpgrade', { count: upgrade }))
      if (!nodeMetaParts.length) {
        nodeMetaParts.push(syncingHint || t('overview.health.nodesOnlineCount', { count: online }))
      }
    } else if (upgrade > 0) {
      nodeBadge = t('overview.health.nodesUpgrade', { count: upgrade })
      nodeBadgeTone = 'warning'
      nodeMetaParts.push(syncingHint || t('overview.health.nodesOnlineCount', { count: online }))
    } else {
      nodeMetaParts.push(syncingHint || t('overview.health.nodesAllOnline'))
    }
  }
  const nodeTarget = offline > 0
    ? '/agents?status=offline'
    : failed > 0
      ? '/agents?status=failed'
      : upgrade > 0
        ? '/agents?status=upgrade'
        : '/agents'
  const nodeSegments = nodesKnown
    ? shares(total, [
        { tone: 'success', count: Math.max(0, online - failed) },
        { tone: 'warning', count: Math.min(failed, online) },
        { tone: 'danger', count: offline }
      ])
    : []

  // ---- 3. Certificates KPI ----
  const certsKnown = known(props.certs)
  const expiring = Math.max(0, Number(props.expiringCerts) || 0)
  const certTone = certsKnown && expiring > 0 ? 'warning' : ''
  const certDotTone = certTone || (certsKnown && props.certs > 0 ? 'success' : 'neutral')
  const certBadge = certsKnown && expiring > 0
    ? t('overview.health.certsExpiringBadge', { count: expiring })
    : ''
  const certMetaParts = []
  if (certsKnown) {
    if (props.certs === 0) {
      certMetaParts.push(t('overview.health.certsEmpty'))
    } else if (expiring > 0) {
      // The summary reports upcoming renewals, not certificate validity.
      if (nextExpiry.value) {
        certMetaParts.push(t('overview.health.certsNextExpiry', { date: nextExpiry.value }))
      } else if (props.certs > expiring) {
        certMetaParts.push(t('overview.health.certsNotExpiring', { count: props.certs - expiring }))
      } else {
        certMetaParts.push(t('overview.health.certsExpiring', { count: expiring }))
      }
    } else {
      certMetaParts.push(t('overview.health.certsNoneExpiring'))
    }
  }
  const certSegments = certsKnown
    ? shares(props.certs, [
        { tone: 'success', count: props.certs - Math.min(expiring, props.certs) },
        { tone: 'warning', count: Math.min(expiring, props.certs) }
      ])
    : []

  const list = [
    {
      key: 'services',
      to: serviceIssues > 0 ? '/services?status=attention' : '/services',
      label: t('overview.health.services'),
      value: servicesKnown ? String(props.services) : unknown,
      valueSuffix: '',
      tone: serviceTone,
      dotTone: serviceDotTone,
      badge: serviceBadge,
      badgeTone: serviceTone || 'warning',
      metaParts: serviceMetaParts,
      segments: serviceSegments
    },
    {
      key: 'nodes',
      to: nodeTarget,
      label: t('overview.health.nodes'),
      value: nodesKnown ? String(online) : unknown,
      valueSuffix: nodesKnown ? ` / ${total}` : '',
      tone: nodeTone,
      dotTone: nodeDotTone,
      badge: nodeBadge,
      badgeTone: nodeBadgeTone,
      hint: syncingHint,
      srHint: syncingHint,
      metaParts: nodeMetaParts,
      segments: nodeSegments
    },
    {
      key: 'certs',
      to: expiring > 0 ? '/certs?expiring=true' : '/certs',
      label: t('overview.health.certs'),
      value: certsKnown ? String(props.certs) : unknown,
      valueSuffix: '',
      tone: certTone,
      dotTone: certDotTone,
      badge: certBadge,
      badgeTone: 'warning',
      metaParts: certMetaParts,
      segments: certSegments
    }
  ]

  // ---- 4. Traffic KPI ----
  if (props.showTraffic) {
    const trafficKnown = known(props.traffic)
    const quota = props.trafficSummary?.quota
    const pct = props.trafficSummary?.percent
    const exceeded = Number(props.trafficSummary?.exceeded) || 0
    const quotaThreshold = quota != null ? quotaColorThreshold(pct) : 'neutral'
    const trafficTone = exceeded > 0 || quotaThreshold === 'danger'
      ? 'danger'
      : quotaThreshold === 'warning'
        ? 'warning'
        : ''
    const trafficDotTone = trafficTone || (trafficKnown ? 'accent' : 'neutral')
    let trafficBadge = ''
    let trafficBadgeTone = trafficTone || 'warning'
    const trafficMetaParts = []
    if (trafficKnown) {
      if (exceeded > 0) {
        trafficBadge = t('overview.health.trafficOverBadge', { count: exceeded })
        trafficBadgeTone = 'danger'
      } else if (quota != null && (quotaThreshold === 'danger' || quotaThreshold === 'warning')) {
        trafficBadge = formatPercentage(pct)
        trafficBadgeTone = quotaThreshold
      }

      if (quota != null && props.trafficSummary.mixed) {
        const count = props.trafficSummary.limited
        trafficMetaParts.push(t('overview.health.limitedUsage', { count, pct: formatPercentage(pct) }, count))
      } else if (quota != null) {
        trafficMetaParts.push(t('overview.health.trafficQuota', {
          pct: formatPercentage(pct),
          quota: formatBytes(quota)
        }))
      } else if (exceeded > 0) {
        trafficMetaParts.push(t('overview.health.trafficOver', { count: exceeded }))
      } else {
        trafficMetaParts.push(t('overview.health.trafficUnlimited'))
      }
    }
    const formattedTraffic = trafficKnown ? splitUnit(formatBytes(props.traffic)) : { value: unknown, suffix: '' }
    list.push({
      key: 'traffic',
      label: t('overview.health.traffic'),
      hint: t('overview.health.trafficHint'),
      value: formattedTraffic.value,
      valueSuffix: formattedTraffic.suffix,
      tone: trafficTone,
      dotTone: trafficDotTone,
      badge: trafficBadge,
      badgeTone: trafficBadgeTone,
      metaParts: trafficMetaParts,
      // Without a quota there is no whole to compare with: no bar.
      segments: trafficKnown && quota != null && pct > 0
        ? [{ tone: quotaThreshold, width: Math.max(2, clampPercent(pct)) }]
        : []
    })
  }
  return list
})
</script>

<style scoped>
.health-hero {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin: 0;
  padding: 0;
  list-style: none;
  gap: var(--space-4);
}

.health-hero--three { grid-template-columns: repeat(3, minmax(0, 1fr)); }

.health-hero__item {
  display: flex;
  min-width: 0;
  container-type: inline-size;
}

.health-stat {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  width: 100%;
  min-width: 0;
  padding: var(--space-4) clamp(1rem, 8cqi, 1.625rem);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  text-decoration: none;
  cursor: pointer;
  box-sizing: border-box;
  transition: border-color var(--duration-fast) var(--ease-default), box-shadow var(--duration-fast) var(--ease-default);
}

.health-stat:hover {
  border-color: var(--color-primary-300);
  box-shadow: var(--shadow-surface-hover);
}

.health-stat:hover .health-stat__label-text { color: var(--color-primary); }
.health-stat:focus-visible { outline-offset: -2px; }

.health-stat__label {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1) var(--space-1-5);
  min-height: 1.375rem;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  line-height: 1.35;
}

.health-stat__label-text {
  min-width: 0;
  margin-inline-end: auto;
  overflow-wrap: anywhere;
}

.health-stat__icon {
  flex-shrink: 0;
  width: 1.375rem;
  height: 1.375rem;
  color: var(--color-primary);
}

.health-stat__dot {
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
}

.health-stat__dot--success { background: var(--color-success-solid); }
.health-stat__dot--accent { background: var(--color-primary); }
.health-stat__dot--warning { background: var(--color-warning-solid); }
.health-stat__dot--danger { background: var(--color-danger-solid); }
.health-stat__dot--neutral { background: var(--color-border-strong); }

.health-stat__value {
  font-size: clamp(1.625rem, 12cqi, 2rem);
  font-weight: var(--font-display);
  letter-spacing: -0.04em;
  line-height: 1.2;
  overflow-wrap: anywhere;
}

.health-stat__value-suffix {
  color: var(--color-text-tertiary);
  font-size: var(--text-md);
  font-weight: var(--font-medium);
  letter-spacing: -0.015em;
}

.health-stat__badge {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: var(--space-0-5) var(--space-1-5);
  border-radius: var(--radius-sm);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  line-height: 1.45;
}

.health-stat__badge--danger {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.health-stat__badge--warning {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.health-stat__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--space-1-5);
  min-height: 1.125rem;
  margin-bottom: var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.health-stat__bar {
  display: flex;
  height: 8px;
  margin-top: auto;
  overflow: hidden;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  mask-image: repeating-linear-gradient(to right, #000 0 5px, transparent 5px 7px);
}

.health-stat__bar-fill {
  height: 100%;
  transition: width var(--duration-slow) var(--ease-default);
}

.health-stat__bar--none { background: transparent; }
.health-stat__bar-fill--success { background: var(--color-health-good); }
.health-stat__bar-fill--warning { background: var(--color-warning-solid); }
.health-stat__bar-fill--danger { background: var(--color-danger-solid); }
.health-stat__bar-fill--neutral { background: var(--color-border-strong); }

@container (max-width: 284px) {
  .health-stat:lang(en) { padding-inline: var(--space-4); }
  .health-stat:lang(en) .health-stat__icon { display: none; }
}

@container (max-width: 228px) {
  .health-stat, .health-stat:lang(en) { padding: var(--space-3-5); }
  .health-stat__icon { display: none; }
  .health-stat__label { font-size: var(--text-xs); gap: var(--space-1); }
  .health-stat__bar { height: 6px; }
  .health-stat__badge { padding-inline: var(--space-1); }
  .health-stat__value { font-size: 1.5rem; }
  .health-stat__value-suffix { font-size: var(--text-base); }
  .health-stat__meta { gap: 0 var(--space-1); }
}

@container (max-width: 180px) {
  .health-stat, .health-stat:lang(en) { padding: var(--space-3); }
  .health-stat__badge .health-stat__dot { display: none; }
  .health-stat__value { font-size: 1.375rem; }
}

@container (max-width: 160px) {
  .health-stat, .health-stat:lang(en) { padding: var(--space-2-5); }
  .health-stat__meta { margin-bottom: var(--space-1); }
  .health-stat__badge { padding-inline: var(--space-0-5); }
}

@container (max-width: 207px) {
  .health-stat:lang(en) .health-stat__label {
    align-content: start;
    min-height: 2.625rem;
  }
  .health-stat:lang(en) .health-stat__label:has(.health-stat__badge) .health-stat__label-text { width: 100%; }
}

@container (max-width: 810px) {
  .health-hero { gap: var(--space-3); }
  .health-hero:not(.health-hero--three) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@container (max-width: 555px) {
  .health-hero { gap: var(--space-2-5); }
  .health-hero--three { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .health-hero--three > .health-hero__item:last-child { grid-column: 1 / -1; }
}
</style>
