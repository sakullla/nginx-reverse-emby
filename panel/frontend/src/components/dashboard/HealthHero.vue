<template>
  <ul
    class="health-hero"
    :class="{ 'health-hero--three': stats.length === 3 }"
    data-testid="health-hero"
    :aria-label="t('overview.health.statsAria')"
  >
    <li v-for="stat in stats" :key="stat.key" class="health-hero__item">
      <RouterLink
        v-if="stat.to"
        :to="stat.to"
        class="health-stat health-stat--interactive"
        :class="stat.tone ? `health-stat--${stat.tone}` : ''"
        :data-tone="stat.tone || undefined"
        :title="stat.hint || undefined"
        :data-testid="`health-stat-${stat.key}`"
      >
        <span class="health-stat__head">
          <span class="health-stat__label-group">
            <span class="health-stat__icon" :class="`health-stat__icon--${stat.iconTone}`" aria-hidden="true">
              <span :class="stat.icon"></span>
            </span>
            <span class="health-stat__label">
              <span v-if="stat.tone" class="health-stat__dot" :class="`health-stat__dot--${stat.tone}`" aria-hidden="true"></span>
              <span>{{ stat.label }}</span>
            </span>
          </span>
          <span class="health-stat__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
        </span>

        <span class="health-stat__value tabular-nums">{{ stat.value }}</span>

        <span class="health-stat__footer">
          <span class="health-stat__meta tabular-nums" :class="stat.metaTone ? `health-stat__meta--${stat.metaTone}` : ''">
            {{ stat.meta }}
          </span>
          <span v-if="stat.bar != null" class="health-stat__bar" aria-hidden="true">
            <span
              class="health-stat__bar-fill"
              :class="`health-stat__bar-fill--${stat.barTone}`"
              :style="{ width: `${stat.bar}%` }"
            ></span>
          </span>
        </span>
        <span v-if="stat.srHint" class="visually-hidden">{{ stat.srHint }}</span>
      </RouterLink>

      <button
        v-else
        type="button"
        class="health-stat health-stat--interactive health-stat--button"
        :class="stat.tone ? `health-stat--${stat.tone}` : ''"
        :data-tone="stat.tone || undefined"
        :title="stat.hint || undefined"
        :data-testid="`health-stat-${stat.key}`"
        @click="emit('open-traffic')"
      >
        <span class="health-stat__head">
          <span class="health-stat__label-group">
            <span class="health-stat__icon" :class="`health-stat__icon--${stat.iconTone}`" aria-hidden="true">
              <span :class="stat.icon"></span>
            </span>
            <span class="health-stat__label">
              <span v-if="stat.tone" class="health-stat__dot" :class="`health-stat__dot--${stat.tone}`" aria-hidden="true"></span>
              <span>{{ stat.label }}</span>
            </span>
          </span>
          <span class="health-stat__arrow i-ph-chart-bar" aria-hidden="true"></span>
        </span>

        <span class="health-stat__value tabular-nums">{{ stat.value }}</span>

        <span class="health-stat__footer">
          <span class="health-stat__meta tabular-nums" :class="stat.metaTone ? `health-stat__meta--${stat.metaTone}` : ''">
            {{ stat.meta }}
          </span>
          <span v-if="stat.bar != null" class="health-stat__bar" aria-hidden="true">
            <span
              class="health-stat__bar-fill"
              :class="`health-stat__bar-fill--${stat.barTone}`"
              :style="{ width: `${stat.bar}%` }"
            ></span>
          </span>
        </span>
      </button>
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
  const serviceBar = servicesKnown && props.services > 0
    ? clampPercent((serviceHealthy / props.services) * 100)
    : null
  const serviceBarTone = serviceIssues > 0 ? (serviceTone === 'danger' ? 'danger' : 'warning') : 'success'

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
  const nodeBar = nodesKnown && total > 0 ? clampPercent((online / total) * 100) : null
  const nodeBarTone = nodeTone === 'danger' ? 'danger' : nodeTone === 'warning' ? 'warning' : 'success'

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
  const certBar = certsKnown && props.certs > 0
    ? clampPercent(((props.certs - Math.min(expiring, props.certs)) / props.certs) * 100)
    : null
  const certBarTone = expiring > 0 ? 'warning' : 'success'

  const list = [
    {
      key: 'services',
      to: serviceIssues > 0 ? '/services?status=attention' : '/services',
      icon: 'i-ph-squares-four',
      iconTone: serviceTone || 'primary',
      label: t('overview.health.services'),
      value: servicesKnown ? String(props.services) : unknown,
      tone: serviceTone,
      meta: serviceMeta,
      metaTone: serviceTone,
      bar: serviceBar,
      barTone: serviceBarTone
    },
    {
      key: 'nodes',
      to: nodeTarget,
      icon: 'i-ph-hard-drives',
      iconTone: nodeTone || 'success',
      label: t('overview.health.nodes'),
      value: nodesKnown ? `${online} / ${total}` : unknown,
      tone: nodeTone,
      hint: syncingHint,
      srHint: syncingHint,
      meta: nodeMetaParts.join(' · '),
      metaTone: nodeTone,
      bar: nodeBar,
      barTone: nodeBarTone
    },
    {
      key: 'certs',
      to: expiring > 0 ? '/certs?expiring=true' : '/certs',
      icon: 'i-ph-certificate',
      iconTone: certTone || 'info',
      label: t('overview.health.certs'),
      value: certsKnown ? String(props.certs) : unknown,
      tone: certTone,
      meta: certMeta,
      metaTone: certTone,
      bar: certBar,
      barTone: certBarTone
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
      iconTone: trafficTone || 'primary',
      label: t('overview.health.traffic'),
      hint: t('overview.health.trafficHint'),
      value: trafficKnown ? formatBytes(props.traffic) : unknown,
      tone: trafficTone,
      meta: trafficMeta,
      metaTone: trafficTone,
      bar: quota != null
        ? (pct > 0 ? Math.max(3, clampPercent(pct)) : 0)
        : (trafficKnown && props.traffic > 0 ? 100 : null),
      barTone: quota != null ? quotaThreshold : 'primary'
    })
  }
  return list
})
</script>

<style scoped>
.health-hero {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--space-4);
  margin: 0;
  padding: 0;
  list-style: none;
}

.health-hero--three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.health-hero__item {
  display: flex;
  min-width: 0;
}

.health-stat {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: var(--space-2-5);
  width: 100%;
  min-width: 0;
  padding: var(--space-4) var(--space-4-5);
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  box-shadow: var(--shadow-surface);
  color: var(--color-text-primary);
  text-decoration: none;
  box-sizing: border-box;
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.health-stat--button {
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.health-stat--warning {
  border-color: color-mix(in srgb, var(--color-warning-border) 80%, var(--color-border-default));
}

.health-stat--danger {
  border-color: color-mix(in srgb, var(--color-danger-border) 85%, var(--color-border-default));
}

.health-stat:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.health-stat--interactive:hover {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

.health-stat__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.health-stat__label-group {
  display: inline-flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.health-stat__icon {
  display: grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  flex-shrink: 0;
  border-radius: var(--radius-md);
  font-size: 1rem;
  border: 1px solid transparent;
}

.health-stat__icon--primary {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-100);
}

.health-stat__icon--success {
  color: var(--color-success-text);
  background: var(--color-success-soft);
  border-color: var(--color-success-border);
}

.health-stat__icon--info {
  color: var(--color-info-text);
  background: var(--color-info-soft);
  border-color: var(--color-info-border);
}

.health-stat__icon--warning {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
  border-color: var(--color-warning-border);
}

.health-stat__icon--danger {
  color: var(--color-danger-text);
  background: var(--color-danger-soft);
  border-color: var(--color-danger-border);
}

.health-stat__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  font-weight: var(--font-medium);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.health-stat__dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  flex-shrink: 0;
}

.health-stat__dot--warning { background: var(--color-warning-solid); }
.health-stat__dot--danger { background: var(--color-danger-solid); }

.health-stat__arrow {
  flex-shrink: 0;
  font-size: 0.9375rem;
  color: var(--color-text-muted);
  opacity: 0.45;
  transform: translate(-1px, 1px);
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.health-stat--interactive:hover .health-stat__arrow,
.health-stat--interactive:focus-visible .health-stat__arrow {
  opacity: 1;
  transform: translate(0, 0);
  color: var(--color-primary);
}

.health-stat__value {
  font-size: var(--text-3xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.03em;
  line-height: 1.15;
  overflow-wrap: anywhere;
  transition: color var(--duration-fast) var(--ease-default);
}

.health-stat--interactive:hover .health-stat__value,
.health-stat--interactive:focus-visible .health-stat__value {
  color: var(--color-primary);
}

.health-stat__footer {
  display: grid;
  gap: var(--space-1-5);
  min-width: 0;
  margin-top: auto;
}

.health-stat__meta {
  min-height: 1.125rem;
  color: var(--color-text-tertiary);
  font-size: var(--text-xs);
  line-height: 1.35;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.health-stat__meta--warning {
  color: var(--color-warning-text);
  font-weight: var(--font-medium);
}

.health-stat__meta--danger {
  color: var(--color-danger-text);
  font-weight: var(--font-medium);
}

.health-stat__bar {
  display: block;
  width: 100%;
  height: 4px;
  border-radius: var(--radius-full);
  background: var(--color-bg-sunken);
  overflow: hidden;
}

.health-stat__bar-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}

.health-stat__bar-fill--primary { background: var(--color-primary); }
.health-stat__bar-fill--success { background: var(--color-success-solid); }
.health-stat__bar-fill--warning { background: var(--color-warning-solid); }
.health-stat__bar-fill--danger { background: var(--color-danger-solid); }
.health-stat__bar-fill--neutral { background: var(--color-text-muted); }

@media (max-width: 960px) {
  .health-hero {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .health-hero--three {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .health-hero,
  .health-hero--three {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--space-3);
  }
  .health-hero--three > .health-hero__item:nth-child(3):last-child {
    grid-column: 1 / -1;
  }
  .health-stat {
    padding: var(--space-3-5);
    gap: var(--space-2);
  }
  .health-stat__icon {
    width: 1.5rem;
    height: 1.5rem;
    font-size: 0.875rem;
  }
  .health-stat__value {
    font-size: var(--text-2xl);
  }
}
</style>
