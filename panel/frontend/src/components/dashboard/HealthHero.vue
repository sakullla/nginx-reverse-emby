<template>
  <ul class="health-hero" data-testid="health-hero" :aria-label="t('overview.health.statsAria')">
    <li v-for="stat in stats" :key="stat.key">
      <RouterLink
        v-if="stat.to"
        :to="stat.to"
        class="health-stat health-stat--interactive"
        :data-tone="stat.tone || undefined"
        :title="stat.hint || undefined"
        :data-testid="`health-stat-${stat.key}`"
      >
        <span class="health-stat__label">
          <span v-if="stat.tone" class="health-stat__dot" :class="`health-stat__dot--${stat.tone}`" aria-hidden="true"></span>
          <span>{{ stat.label }}</span>
          <span class="health-stat__arrow i-ph-arrow-up-right" aria-hidden="true"></span>
        </span>
        <span class="health-stat__value tabular-nums">{{ stat.value }}</span>
        <span v-if="stat.srHint" class="visually-hidden">{{ stat.srHint }}</span>
      </RouterLink>
      <button
        v-else
        type="button"
        class="health-stat health-stat--interactive health-stat--button"
        :title="stat.hint || undefined"
        :data-testid="`health-stat-${stat.key}`"
        @click="emit('open-traffic')"
      >
        <span class="health-stat__label">
          <span>{{ stat.label }}</span>
          <span class="health-stat__arrow i-ph-chart-bar" aria-hidden="true"></span>
        </span>
        <span class="health-stat__value tabular-nums">{{ stat.value }}</span>
      </button>
    </li>
  </ul>
</template>

<script setup>
// Key numbers only. Problems belong to the attention list next to them.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { connectedAgentCount } from '../../utils/agentHelpers'
import { formatBytes } from '../../utils/trafficStats'
import { useI18n } from '../../i18n'

const props = defineProps({
  // null = not known (loading or failed): shown as a dash.
  services: { type: Number, default: null },
  // Server status counts: { all, online, offline, pending }.
  nodes: { type: Object, default: null },
  certs: { type: Number, default: null },
  // Bytes used in the current cycle; the number is left out without `showTraffic`.
  traffic: { type: Number, default: null },
  showTraffic: { type: Boolean, default: false }
})

const emit = defineEmits(['open-traffic'])
const { t } = useI18n()

function known(value) {
  return typeof value === 'number' && Number.isFinite(value)
}

const stats = computed(() => {
  const unknown = t('overview.health.unknown')
  // Connected nodes that still sync or failed to sync count as online.
  const total = props.nodes?.all
  const online = connectedAgentCount(props.nodes)
  const offline = Number(props.nodes?.offline) || 0
  const pending = Number(props.nodes?.pending) || 0
  const nodeTone = known(total) && known(online) && offline > 0
    ? (online === 0 && total > 0 ? 'danger' : 'warning')
    : ''
  const syncingHint = pending > 0 ? t('overview.health.syncing', { count: pending }) : ''
  const list = [
    {
      key: 'services',
      to: '/services',
      label: t('overview.health.services'),
      value: known(props.services) ? String(props.services) : unknown
    },
    {
      key: 'nodes',
      to: '/agents',
      label: t('overview.health.nodes'),
      value: known(total) && known(online) ? `${online} / ${total}` : unknown,
      tone: nodeTone,
      hint: syncingHint,
      srHint: syncingHint
    },
    {
      key: 'certs',
      to: '/certs',
      label: t('overview.health.certs'),
      value: known(props.certs) ? String(props.certs) : unknown
    }
  ]
  if (props.showTraffic) {
    list.push({
      key: 'traffic',
      label: t('overview.health.traffic'),
      hint: t('overview.health.trafficHint'),
      value: known(props.traffic) ? formatBytes(props.traffic) : unknown
    })
  }
  return list
})
</script>

<style scoped>
.health-hero {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(0, 1fr);
  gap: var(--space-4);
  margin: 0;
  padding: 0;
  list-style: none;
}

.health-stat {
  display: grid;
  justify-content: start;
  gap: var(--space-1);
  min-width: 0;
  border-radius: var(--radius-sm);
  color: var(--color-text-primary);
  text-decoration: none;
}

.health-stat--button {
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.health-stat:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.health-stat__label {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-tertiary);
  font-size: var(--text-sm);
  transition: color var(--duration-fast) var(--ease-default);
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
  font-size: 0.875rem;
  color: var(--color-text-muted);
  opacity: 0;
  transform: translateX(-2px);
  transition:
    opacity var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.health-stat__value {
  font-size: var(--text-3xl);
  font-weight: var(--font-semibold);
  letter-spacing: -0.03em;
  line-height: 1.2;
  overflow-wrap: anywhere;
  transition: color var(--duration-fast) var(--ease-default);
}

.health-stat--interactive:hover .health-stat__label,
.health-stat--interactive:focus-visible .health-stat__label {
  color: var(--color-text-secondary);
}

.health-stat--interactive:hover .health-stat__arrow,
.health-stat--interactive:focus-visible .health-stat__arrow {
  opacity: 1;
  transform: translateX(0);
  color: var(--color-primary);
}

.health-stat--interactive:hover .health-stat__value,
.health-stat--interactive:focus-visible .health-stat__value {
  color: var(--color-primary);
}

@media (hover: none) {
  .health-stat__arrow {
    opacity: 0.5;
    transform: none;
  }
}

@media (max-width: 640px) {
  .health-hero {
    grid-auto-flow: row;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .health-hero:not(:has(> :nth-child(4))) { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .health-stat__value { font-size: var(--text-2xl); }
}
</style>
