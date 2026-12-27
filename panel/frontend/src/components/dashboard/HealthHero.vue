<template>
  <section
    class="health-hero"
    :class="`health-hero--${tone}`"
    data-testid="health-hero"
    :data-state="state"
    :aria-label="t('overview.health.ariaLabel')"
  >
    <ul class="health-hero__stats" :aria-label="t('overview.health.statsAria')">
      <li v-for="stat in stats" :key="stat.key" class="health-hero__stat-cell">
        <RouterLink
          :to="stat.to"
          class="health-stat"
          :class="[`health-stat--${stat.key}`, { 'health-stat--warn': stat.warn }]"
          :data-testid="`health-stat-${stat.key}`"
        >
          <span class="health-stat__label">
            {{ stat.label }}
            <span class="health-stat__chevron i-ph-arrow-up-right" aria-hidden="true"></span>
          </span>
          <span class="health-stat__value tabular-nums">{{ stat.value }}</span>
          <!-- Each "label value" part stays on one line; narrow cells wrap only between parts. -->
          <span class="health-stat__detail tabular-nums" data-testid="health-stat-detail"><template
            v-for="(part, index) in stat.detailParts"
            :key="index"
          ><template v-if="index"> · </template><span :class="{ 'health-stat__detail-part': stat.detailParts.length > 1 }">{{ part }}</span></template></span>
        </RouterLink>
      </li>
      <li class="health-stat health-hero__status" :class="{ 'health-hero__status--action': state === 'attention' }">
        <span class="health-stat__label">
          {{ t('overview.health.label') }}
          <span v-if="state === 'attention'" class="health-stat__chevron i-ph-arrow-down" aria-hidden="true"></span>
        </span>
        <h2 class="health-hero__headline" data-testid="health-hero-headline">
          <button
            v-if="state === 'attention'"
            type="button"
            :title="t('overview.health.review')"
            data-testid="health-review"
            @click="$emit('review')"
          >{{ headline }}</button>
          <template v-else>{{ headline }}</template>
        </h2>
        <span class="health-stat__detail">{{ subline }}</span>
      </li>
    </ul>

    <div v-if="$slots.default" class="health-hero__body">
      <slot />
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { connectedAgentCount } from '../../utils/agentHelpers'
import { useI18n } from '../../i18n'

defineEmits(['review'])

const props = defineProps({
  // loading | error | attention | clear | empty
  state: {
    type: String,
    default: 'loading',
    validator: (value) => ['loading', 'error', 'attention', 'clear', 'empty'].includes(value)
  },
  attentionCount: { type: Number, default: 0 },
  criticalCount: { type: Number, default: null },
  // danger | warning | info — the most severe attention item
  severity: { type: String, default: '' },
  services: { type: Object, default: () => ({ total: null, web: 0, port: 0 }) },
  nodes: { type: Object, default: () => ({ online: null, total: null }) },
  certs: { type: Object, default: () => ({ total: null, expiring: 0 }) }
})

const { t } = useI18n()

const tone = computed(() => {
  if (props.state === 'attention') return props.severity === 'danger' ? 'danger' : 'warning'
  if (props.state === 'clear') return 'success'
  if (props.state === 'error') return 'warning'
  if (props.state === 'empty') return 'accent'
  return 'neutral'
})

const headline = computed(() => {
  if (props.state === 'attention') return t('overview.health.attention', { count: props.attentionCount })
  return t(`overview.health.${props.state}`)
})

const subline = computed(() => {
  if (props.state === 'attention' && props.criticalCount != null) {
    return t('overview.health.breakdown', { critical: props.criticalCount, warning: props.attentionCount - props.criticalCount })
  }
  return t(`overview.health.${props.state}Sub`)
})

// Split "网站 420 · 端口 139" into its parts so a part never breaks inside.
function detailParts(detail) {
  return String(detail || '').split(' · ').filter(Boolean)
}

function known(value) {
  return typeof value === 'number' && Number.isFinite(value)
}

const stats = computed(() => baseStats.value.map((stat) => ({ ...stat, detailParts: detailParts(stat.detail) })))

const baseStats = computed(() => {
  const unknown = t('overview.health.unknown')
  const servicesTotal = props.services?.total
  const nodesTotal = props.nodes?.total
  // Same status semantics and categories as the attention list: "offline" is
  // the server's offline count only; sync-failed nodes are connected (online)
  // and named apart. Pending nodes are connected and still syncing, so they
  // count as online without a detail of their own (the attention list does
  // not list them either).
  const nodesOffline = known(props.nodes?.offline)
    ? Math.max(0, props.nodes.offline)
    : (known(nodesTotal) && known(props.nodes?.online) ? Math.max(0, nodesTotal - props.nodes.online) : 0)
  const nodesFailed = Math.max(0, Number(props.nodes?.failed) || 0)
  const nodesOnline = connectedAgentCount({ all: nodesTotal, online: props.nodes?.online, offline: props.nodes?.offline })
  const nodeParts = [
    nodesOffline > 0 ? t('overview.health.nodesOffline', { count: nodesOffline }) : '',
    nodesFailed > 0 ? t('overview.health.nodesFailed', { count: nodesFailed }) : ''
  ].filter(Boolean)
  let nodesTarget = '/agents'
  if (nodesOffline > 0) nodesTarget = '/agents?status=offline'
  else if (nodesFailed > 0) nodesTarget = '/agents?status=failed'
  const certsTotal = props.certs?.total
  const certsExpiring = Number(props.certs?.expiring) || 0
  return [
    {
      key: 'services',
      to: '/services',
      label: t('overview.health.services'),
      value: known(servicesTotal) ? String(servicesTotal) : unknown,
      detail: known(servicesTotal)
        ? t('overview.health.servicesDetail', { web: Number(props.services?.web) || 0, port: Number(props.services?.port) || 0 })
        : '',
      warn: false
    },
    {
      key: 'nodes',
      to: nodesTarget,
      label: t('overview.health.nodes'),
      value: known(nodesTotal) && known(nodesOnline) ? `${nodesOnline} / ${nodesTotal}` : unknown,
      detail: props.nodes?.synced ? t('overview.health.synced') : nodeParts.length
        ? nodeParts.join(' · ')
        : (known(nodesTotal) ? t(nodesTotal ? 'overview.health.nodesAllOnline' : 'overview.health.noNodes') : ''),
      warn: nodesOffline > 0 || nodesFailed > 0
    },
    {
      key: 'certs',
      to: certsExpiring > 0 ? '/certs?expiring=true' : '/certs',
      label: t('overview.health.certs'),
      value: known(certsTotal) ? String(certsTotal) : unknown,
      detail: certsExpiring > 0
        ? t('overview.health.certsExpiring', { count: certsExpiring })
        : (known(certsTotal) ? t(certsTotal ? 'overview.health.certsHealthy' : 'overview.health.noCerts') : ''),
      warn: certsExpiring > 0
    }
  ]
})
</script>

<style scoped>
.health-hero {
  min-width: 0;
  container-type: inline-size;
}

.health-hero__stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  list-style: none;
  margin: 0;
  padding: var(--space-2);
  background: var(--color-bg-surface);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-surface);
}

.health-hero__stat-cell {
  position: relative;
  display: flex;
  min-width: 0;
}

.health-stat {
  --stat-color: var(--color-primary);
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-3-5) var(--space-4);
  min-width: 0;
  border-radius: var(--radius-md);
  color: var(--color-text-primary);
  text-decoration: none;
  transition: background-color var(--duration-fast) var(--ease-default);
}

a.health-stat:is(:hover, :focus-visible),
.health-hero__status--action:is(:hover, :focus-within) {
  background: var(--color-bg-subtle);
}

.health-stat__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-height: 1.25rem;
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.health-hero--danger .health-hero__status { --stat-color: var(--color-danger-text); }
.health-hero--success .health-hero__status { --stat-color: var(--color-success-text); }
.health-hero--warning .health-hero__status { --stat-color: var(--color-warning-text); }
.health-hero--neutral .health-hero__status { --stat-color: var(--color-text-secondary); }

.health-stat__chevron {
  color: var(--color-text-muted);
  font-size: 0.75rem;
  opacity: 0.45;
  transition: opacity var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}
.health-stat:is(:hover, :focus-within) .health-stat__label { color: var(--color-text-primary); }
.health-stat:is(:hover, :focus-within) .health-stat__chevron { opacity: 1; color: var(--color-primary); }

.health-stat__value,
.health-hero__headline {
  display: flex;
  align-items: center;
  min-width: 0;
  min-height: 2.125rem;
  font-size: var(--text-3xl);
  font-weight: var(--font-semibold);
  line-height: 1.2;
  letter-spacing: -0.03em;
  overflow-wrap: anywhere;
}

.health-hero__headline {
  margin: 0;
  font-size: var(--text-2xl);
  line-height: 1.35;
  color: var(--stat-color);
  letter-spacing: -0.02em;
}

.health-hero__headline button {
  padding: 0;
  border: 0;
  background: none;
  font: inherit;
  letter-spacing: inherit;
  cursor: pointer;
  text-align: start;
  color: inherit;
}
.health-hero__headline button::after { content: ''; position: absolute; inset: 0; border-radius: var(--radius-md); }
.health-hero__headline button:focus-visible { outline: none; }
.health-hero__headline button:focus-visible::after { box-shadow: var(--shadow-focus); }

.health-stat__detail {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
  line-height: 1.45;
}
.health-stat--warn .health-stat__detail { color: var(--color-warning-text); }
.health-stat__detail-part { display: inline-block; max-width: 100%; overflow-wrap: anywhere; }

@container (max-width: 990px) {
  .health-stat { padding: var(--space-3); }
  .health-stat__value { font-size: 1.5rem; }
  .health-hero__headline { font-size: var(--text-xl); }
}
@container (max-width: 720px) {
  .health-hero__stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .health-stat { padding: var(--space-2-5) var(--space-3); gap: var(--space-1); }
  .health-stat__value { font-size: var(--text-2xl); }
  .health-stat__value, .health-hero__headline { min-height: 1.75rem; }
}
@container (max-width: 390px) {
  .health-stat { padding: var(--space-2); }
  .health-stat__label { font-size: var(--text-xs); }
  .health-stat__detail { text-wrap: balance; }
  .health-hero__headline { font-size: var(--text-lg); }
}
</style>
