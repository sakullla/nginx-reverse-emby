<template>
  <section
    class="health-hero"
    :class="`health-hero--${tone}`"
    data-testid="health-hero"
    :data-state="state"
    :aria-label="t('overview.health.ariaLabel')"
  >
    <div class="health-hero__top">
      <div class="health-hero__status">
        <span class="health-hero__badge" aria-hidden="true">
          <span :class="statusIcon"></span>
        </span>
        <div class="health-hero__text">
          <h2 class="health-hero__headline" data-testid="health-hero-headline">{{ headline }}</h2>
          <p class="health-hero__sub">{{ subline }}</p>
        </div>
      </div>

      <ul class="health-hero__stats" :aria-label="t('overview.health.statsAria')">
        <li v-for="stat in stats" :key="stat.key" class="health-hero__stat-cell">
          <RouterLink
            :to="stat.to"
            class="health-stat"
            :class="{ 'health-stat--warn': stat.warn }"
            :data-testid="`health-stat-${stat.key}`"
          >
            <span class="health-stat__head">
              <span class="health-stat__label">
                <span :class="stat.icon" aria-hidden="true"></span>
                {{ stat.label }}
              </span>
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
      </ul>
    </div>

    <div v-if="$slots.default" class="health-hero__body">
      <slot />
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from '../../i18n'

const props = defineProps({
  // loading | error | attention | clear | empty
  state: {
    type: String,
    default: 'loading',
    validator: (value) => ['loading', 'error', 'attention', 'clear', 'empty'].includes(value)
  },
  attentionCount: { type: Number, default: 0 },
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

const statusIcon = computed(() => {
  switch (props.state) {
    case 'attention':
      return props.severity === 'danger' ? 'i-ph-warning-circle' : 'i-ph-warning'
    case 'clear':
      return 'i-ph-check-circle'
    case 'error':
      return 'i-ph-cloud-slash'
    case 'empty':
      return 'i-ph-rocket-launch'
    default:
      return 'i-ph-heartbeat'
  }
})

const headline = computed(() => {
  if (props.state === 'attention') return t('overview.health.attention', { count: props.attentionCount })
  return t(`overview.health.${props.state}`)
})

const subline = computed(() => t(`overview.health.${props.state}Sub`))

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
  const nodesOnline = known(props.nodes?.offline) && known(nodesTotal)
    ? Math.max(0, nodesTotal - nodesOffline)
    : props.nodes?.online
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
      icon: 'i-ph-stack',
      label: t('overview.health.services'),
      value: known(servicesTotal) ? String(servicesTotal) : unknown,
      detail: t('overview.health.servicesDetail', { web: Number(props.services?.web) || 0, port: Number(props.services?.port) || 0 }),
      warn: false
    },
    {
      key: 'nodes',
      to: nodesTarget,
      icon: 'i-ph-hard-drives',
      label: t('overview.health.nodes'),
      value: known(nodesTotal) && known(nodesOnline) ? `${nodesOnline} / ${nodesTotal}` : unknown,
      detail: nodeParts.length
        ? nodeParts.join(' · ')
        : (known(nodesTotal) ? t('overview.health.nodesAllOnline') : ''),
      warn: nodesOffline > 0 || nodesFailed > 0
    },
    {
      key: 'certs',
      to: certsExpiring > 0 ? '/certs?expiring=true' : '/certs',
      icon: 'i-ph-shield-check',
      label: t('overview.health.certs'),
      value: known(certsTotal) ? String(certsTotal) : unknown,
      detail: certsExpiring > 0
        ? t('overview.health.certsExpiring', { count: certsExpiring })
        : (known(certsTotal) ? t('overview.health.certsHealthy') : ''),
      warn: certsExpiring > 0
    }
  ]
})
</script>

<style scoped>
.health-hero {
  --hero-tone: var(--color-text-tertiary);
  --hero-tone-soft: var(--color-bg-subtle);
  --hero-tone-border: var(--color-border-subtle);
  position: relative;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-container-lg, var(--radius-container));
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface, var(--shadow-sm));
  overflow: hidden;
}

.health-hero::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  background: var(--hero-tone);
  opacity: 0.65;
  pointer-events: none;
}

.health-hero--success {
  --hero-tone: var(--color-success-text, var(--color-success));
  --hero-tone-soft: var(--color-success-soft, var(--color-success-subtle));
  --hero-tone-border: var(--color-success-border);
}

.health-hero--warning {
  --hero-tone: var(--color-warning-text, var(--color-warning));
  --hero-tone-soft: var(--color-warning-soft, var(--color-warning-subtle));
  --hero-tone-border: var(--color-warning-border);
}

.health-hero--danger {
  --hero-tone: var(--color-danger-text, var(--color-danger));
  --hero-tone-soft: var(--color-danger-soft, var(--color-danger-subtle));
  --hero-tone-border: var(--color-danger-border);
}

.health-hero--accent {
  --hero-tone: var(--color-primary);
  --hero-tone-soft: var(--color-primary-subtle);
  --hero-tone-border: color-mix(in srgb, var(--color-primary) 26%, var(--color-border-subtle));
}

.health-hero__top {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  align-items: center;
  gap: var(--space-5);
  padding: var(--space-5) var(--space-6);
  background: linear-gradient(115deg, color-mix(in srgb, var(--hero-tone-soft) 58%, transparent), transparent 56%);
}

.health-hero__status {
  display: flex;
  align-items: center;
  gap: var(--space-4);
  min-width: 0;
}

.health-hero__badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 3.25rem;
  height: 3.25rem;
  flex-shrink: 0;
  border-radius: var(--radius-container);
  border: 1px solid var(--hero-tone-border);
  background: var(--hero-tone-soft);
  color: var(--hero-tone);
  box-shadow: var(--shadow-xs);
}

.health-hero__badge > span {
  width: 1.65rem;
  height: 1.65rem;
}

.health-hero__text {
  min-width: 0;
}

.health-hero__headline {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  line-height: 1.25;
  letter-spacing: -0.025em;
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
}

.health-hero__sub {
  margin: var(--space-1) 0 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.health-hero__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-2-5);
  margin: 0;
  padding: 0;
  list-style: none;
}

.health-hero__stat-cell {
  display: flex;
  min-width: 0;
}

.health-stat {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
  padding: var(--space-3) var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  color: inherit;
  text-decoration: none;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.health-stat:hover {
  background: var(--color-bg-hover);
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-xs);
  transform: translateY(-1px);
}

.health-stat:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.health-stat--warn {
  border-color: var(--color-warning-border);
  background: color-mix(in srgb, var(--color-warning-soft) 45%, var(--color-bg-surface));
}

.health-stat__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5);
  min-width: 0;
}

.health-stat__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
}

.health-stat__label > span {
  width: 0.95rem;
  height: 0.95rem;
  flex-shrink: 0;
}

.health-stat__chevron {
  width: 0.85rem;
  height: 0.85rem;
  color: var(--color-text-muted);
  opacity: 0;
  flex-shrink: 0;
  transition: opacity var(--duration-fast) var(--ease-default), transform var(--duration-fast) var(--ease-default);
}

.health-stat:hover .health-stat__chevron {
  opacity: 1;
  color: var(--color-primary);
  transform: translate(1px, -1px);
}

.health-stat__value {
  margin: 0;
  font-size: var(--text-2xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.02em;
  line-height: 1.2;
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.health-stat__detail {
  margin: 0;
  min-height: 1.1em;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
}

.health-stat--warn .health-stat__detail {
  color: var(--color-warning-text, var(--color-warning));
  font-weight: var(--font-medium);
}

.health-hero__body {
  border-top: 1px solid var(--color-border-subtle);
}

@media (max-width: 1100px) {
  .health-hero__top {
    grid-template-columns: 1fr;
    gap: var(--space-4);
  }
}

@media (max-width: 640px) {
  .health-hero__top {
    padding: var(--space-4);
  }

  .health-hero__badge {
    width: 2.75rem;
    height: 2.75rem;
  }

  .health-hero__badge > span {
    width: 1.45rem;
    height: 1.45rem;
  }

  .health-hero__headline {
    font-size: var(--text-xl);
  }

  .health-hero__stats {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-1-5);
  }

  .health-stat {
    padding: var(--space-2) var(--space-2);
  }

  .health-stat__chevron {
    display: none;
  }

  .health-stat__value {
    font-size: var(--text-lg);
  }

  .health-stat__detail {
    white-space: normal;
  }

  .health-stat__detail-part {
    overflow-wrap: anywhere;
  }
}
</style>
