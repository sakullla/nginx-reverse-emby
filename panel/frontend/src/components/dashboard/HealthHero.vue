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
          <span class="health-stat__icon-badge" aria-hidden="true">
            <span class="health-stat__icon" :class="stat.icon"></span>
          </span>
          <span class="health-stat__label-text">{{ stat.label }}</span>
          <span v-if="stat.tone" class="health-stat__dot" :class="`health-stat__dot--${stat.tone}`" aria-hidden="true"></span>
          <span class="health-stat__arrow i-ph-arrow-right" aria-hidden="true"></span>
        </span>

        <span class="health-stat__value tabular-nums">{{ stat.value }}</span>

        <span class="health-stat__meta tabular-nums">{{ stat.meta }}</span>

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
import { connectedAgentCount } from '../../utils/agentHelpers'
import { formatBytes, formatPercentage, quotaColorThreshold } from '../../utils/trafficStats'
import { useI18n } from '../../i18n'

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
  // Bytes used in the current cycle; the card is omitted without `showTraffic`.
  traffic: { type: Number, default: null },
  // Optional result of summarizeTrafficUsage(agents) for quota progress & alerts.
  trafficSummary: { type: Object, default: null },
  showTraffic: { type: Boolean, default: false }
})

const emit = defineEmits(['open-traffic'])
const { t } = useI18n()

function known(value) {
  return typeof value === 'number' && Number.isFinite(value)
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
  const attentionListCount = Array.isArray(props.serviceSummary?.attention) ? props.serviceSummary.attention.length : 0
  const byStatus = props.serviceSummary?.by_status || {}
  const statusIssues = (Number(byStatus.failed) || 0) + (Number(byStatus.degraded) || 0) + (Number(byStatus.blocked) || 0)
  const serviceIssues = Math.max(attentionListCount, statusIssues)
  const serviceHealthy = servicesKnown ? Math.max(0, props.services - serviceIssues) : 0
  const serviceTone = servicesKnown && serviceIssues > 0
    ? ((Number(byStatus.failed) || 0) > 0 || serviceHealthy === 0 ? 'danger' : 'warning')
    : ''
  let serviceMeta = ''
  if (servicesKnown) {
    if (props.services === 0) {
      serviceMeta = t('overview.health.servicesEmpty')
    } else if (serviceIssues > 0) {
      serviceMeta = t('overview.health.servicesSummary', { healthy: serviceHealthy, issues: serviceIssues }, serviceIssues)
    } else if (known(props.serviceSummary?.web) || known(props.serviceSummary?.port)) {
      serviceMeta = t('overview.health.servicesSplit', {
        web: Number(props.serviceSummary?.web) || 0,
        port: Number(props.serviceSummary?.port) || 0
      })
    } else {
      serviceMeta = t('overview.health.servicesHealthy')
    }
  }
  const serviceFailed = Math.min(serviceIssues, Number(byStatus.failed) || 0)
  const serviceSegments = servicesKnown
    ? shares(props.services, [
        { tone: 'success', count: serviceHealthy },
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
  const syncingHint = pending > 0 ? t('overview.health.syncing', { count: pending }, pending) : ''
  const nodeMetaParts = []
  if (nodesKnown) {
    if (total === 0) {
      nodeMetaParts.push(t('overview.health.nodesEmpty'))
    } else {
      if (offline > 0) nodeMetaParts.push(t('overview.health.nodesOffline', { count: offline }))
      if (failed > 0) nodeMetaParts.push(t('overview.health.nodesFailed', { count: failed }))
      if (upgrade > 0) nodeMetaParts.push(t('overview.health.nodesUpgrade', { count: upgrade }))
      if (!nodeMetaParts.length) {
        nodeMetaParts.push(syncingHint || t('overview.health.nodesAllOnline'))
      }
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
  let certMeta = ''
  if (certsKnown) {
    if (props.certs === 0) certMeta = t('overview.health.certsEmpty')
    else if (expiring > 0) certMeta = t('overview.health.certsExpiring', { count: expiring })
    else certMeta = t('overview.health.certsAllValid')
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
      icon: 'i-ph-squares-four',
      to: serviceIssues > 0 ? '/services?status=attention' : '/services',
      label: t('overview.health.services'),
      value: servicesKnown ? String(props.services) : unknown,
      tone: serviceTone,
      meta: serviceMeta,
      segments: serviceSegments
    },
    {
      key: 'nodes',
      icon: 'i-ph-hard-drives',
      to: nodeTarget,
      label: t('overview.health.nodes'),
      value: nodesKnown ? `${online} / ${total}` : unknown,
      tone: nodeTone,
      hint: syncingHint,
      srHint: syncingHint,
      meta: nodeMetaParts.join(' · '),
      segments: nodeSegments
    },
    {
      key: 'certs',
      icon: 'i-ph-certificate',
      to: expiring > 0 ? '/certs?expiring=true' : '/certs',
      label: t('overview.health.certs'),
      value: certsKnown ? String(props.certs) : unknown,
      tone: certTone,
      meta: certMeta,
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
    let trafficMeta = ''
    if (trafficKnown) {
      if (exceeded > 0) {
        trafficMeta = t('overview.health.trafficOver', { count: exceeded })
      } else if (quota != null) {
        trafficMeta = t('overview.health.trafficQuota', {
          pct: formatPercentage(pct),
          quota: formatBytes(quota)
        })
      } else {
        trafficMeta = t('overview.health.trafficUnlimited')
      }
    }
    list.push({
      key: 'traffic',
      icon: 'i-ph-chart-line-up',
      label: t('overview.health.traffic'),
      hint: t('overview.health.trafficHint'),
      value: trafficKnown ? formatBytes(props.traffic) : unknown,
      tone: trafficTone,
      meta: trafficMeta,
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
/* Four independent KPI situational cards (three when traffic is disabled). */
.health-hero {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-4);
  margin: 0;
  padding: 0;
  list-style: none;
}

.health-hero--three { grid-template-columns: repeat(3, minmax(0, 1fr)); }

.health-hero__item {
  display: flex;
  min-width: 0;
}

.health-stat {
  --stat-accent: var(--color-chart-1);
  --stat-accent-ink: var(--color-primary);
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-content: start;
  width: 100%;
  min-width: 0;
  padding: var(--space-4-5) var(--space-5) var(--space-5);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  background-image: radial-gradient(
    115% 75% at 100% 0%,
    color-mix(in srgb, var(--stat-accent) 10%, transparent) 0%,
    transparent 68%
  );
  box-shadow: var(--shadow-surface);
  color: var(--color-text-primary);
  font: inherit;
  text-align: start;
  text-decoration: none;
  cursor: pointer;
  overflow: hidden;
  box-sizing: border-box;
  transition:
    transform var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

/* Specular top micro-highlight accent strip */
.health-stat::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 2px;
  background: linear-gradient(
    90deg,
    color-mix(in srgb, var(--stat-accent) 72%, transparent) 0%,
    color-mix(in srgb, var(--stat-accent) 18%, transparent) 62%,
    transparent 100%
  );
  opacity: 0.72;
  pointer-events: none;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.health-stat--services {
  --stat-accent: var(--color-chart-1);
  --stat-accent-ink: var(--color-primary);
}

.health-stat--nodes {
  --stat-accent: var(--color-success-solid);
  --stat-accent-ink: var(--color-success-text);
}

.health-stat--certs {
  --stat-accent: var(--color-chart-3);
  --stat-accent-ink: var(--color-proto-tcp-text);
}

.health-stat--traffic {
  --stat-accent: var(--color-chart-2);
  --stat-accent-ink: var(--color-info-text);
}

.health-stat[data-tone="warning"] {
  --stat-accent: var(--color-warning-solid);
  --stat-accent-ink: var(--color-warning-text);
  border-color: color-mix(in srgb, var(--color-warning-border) 72%, var(--color-border-default));
}

.health-stat[data-tone="danger"] {
  --stat-accent: var(--color-danger-solid);
  --stat-accent-ink: var(--color-danger-text);
  border-color: color-mix(in srgb, var(--color-danger-border) 76%, var(--color-border-default));
}

.health-stat:hover {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--stat-accent) 44%, var(--color-border-strong));
  box-shadow: var(--shadow-surface-hover);
}

.health-stat:hover::before {
  opacity: 1;
}

.health-stat:active {
  transform: translateY(0);
}

.health-stat:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.health-stat__label {
  display: flex;
  align-items: center;
  gap: var(--space-2-5);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.health-stat__icon-badge {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  flex-shrink: 0;
  border-radius: var(--radius-lg);
  color: var(--stat-accent-ink);
  background: color-mix(in srgb, var(--stat-accent) 13%, var(--color-bg-surface));
  border: 1px solid color-mix(in srgb, var(--stat-accent) 26%, transparent);
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.25),
    0 2px 8px -3px color-mix(in srgb, var(--stat-accent) 32%, transparent);
  transition: transform var(--duration-fast) var(--ease-default);
}

.health-stat:hover .health-stat__icon-badge {
  transform: scale(1.04);
}

.health-stat__icon {
  font-size: 1.0625rem;
}

.health-stat__label-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.health-stat__dot {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  border-radius: var(--radius-full);
}

.health-stat__dot--warning {
  background: var(--color-warning-solid);
  box-shadow: 0 0 0 3px var(--color-warning-glow);
}

.health-stat__dot--danger {
  background: var(--color-danger-solid);
  box-shadow: 0 0 0 3px var(--color-danger-glow);
}

.health-stat__arrow {
  flex-shrink: 0;
  margin-left: auto;
  color: var(--stat-accent-ink);
  font-size: 0.875rem;
  opacity: 0;
  transform: translateX(-4px);
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-normal) var(--ease-default);
}

.health-stat:is(:hover, :focus-visible) .health-stat__arrow {
  opacity: 1;
  transform: none;
}

.health-stat__value {
  margin-top: var(--space-3);
  font-size: 1.875rem;
  font-weight: var(--font-bold);
  letter-spacing: -0.035em;
  line-height: 1.12;
  overflow-wrap: anywhere;
}

.health-stat__meta {
  min-height: 1.125rem;
  margin-top: var(--space-1-5);
  overflow: hidden;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.health-stat__bar {
  display: flex;
  gap: 2px;
  height: 6px;
  margin-top: var(--space-3-5);
  overflow: hidden;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
}

.health-stat__bar--none { background: transparent; }

.health-stat__bar-fill {
  display: block;
  height: 100%;
  border-radius: var(--radius-full);
  transition: width var(--duration-slow) var(--ease-default);
}

.health-stat__bar-fill--success { background: var(--color-meter-gradient, var(--color-success-solid)); }
.health-stat__bar-fill--warning { background: var(--color-meter-warning-gradient, var(--color-warning-solid)); }
.health-stat__bar-fill--danger { background: var(--color-meter-danger-gradient, var(--color-danger-solid)); }
.health-stat__bar-fill--neutral { background: linear-gradient(90deg, var(--color-chart-1), var(--color-chart-2)); }

@media (max-width: 960px) {
  .health-hero { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .health-hero--three { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}

@media (max-width: 640px) {
  .health-hero { gap: var(--space-3); }
  .health-hero--three { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .health-hero--three > .health-hero__item:last-child { grid-column: 1 / -1; }
  .health-stat { padding: var(--space-3-5) var(--space-4) var(--space-4); }
  .health-stat__icon-badge { width: 1.75rem; height: 1.75rem; border-radius: var(--radius-md); }
  .health-stat__icon { font-size: 0.9375rem; }
  .health-stat__label { gap: var(--space-2); }
  .health-stat__value { margin-top: var(--space-2); font-size: 1.5rem; }
  .health-stat__meta { margin-top: var(--space-1); }
  .health-stat__bar { margin-top: var(--space-2-5); }
}
</style>
