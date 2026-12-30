<template>
  <ResourceList
    class="agent-table"
    :class="{
      'agent-table--bulk': selectable,
      'agent-table--actions': showActions && !selectable,
      'agent-table--no-traffic': !showTraffic,
    }"
    :aria-label="t('agents.table.listAria')"
    data-testid="agent-table"
  >
    <template #header>
      <label v-if="selectable" class="agent-table__select-all">
        <input
          type="checkbox"
          class="agent-table__checkbox"
          :checked="allSelected"
          :indeterminate.prop="indeterminate"
          :disabled="busy || !agents.some(canDelete)"
          data-testid="agent-table-select-all"
          @change="$emit('select-all')"
        />
        {{ t('agents.table.selectAll') }}
      </label>
      <ListSortButton
        v-else-if="sortField"
        field="name"
        default-order="asc"
        :label="t('agents.table.colNode')"
        :sort="sortField"
        :order="sortOrder"
        data-testid="agents-sort-name"
        @sort="onSort"
      />
      <span v-else>{{ t('agents.table.colNode') }}</span>
      <span>{{ t('agents.table.colStatus') }}</span>
      <span class="agent-table__col-resources" :aria-label="t('agents.table.colResources')">
        <span>{{ t('agents.table.cpuShort') }}</span>
        <span>{{ t('agents.table.memShort') }}</span>
        <span>{{ t('agents.table.diskShort') }}</span>
      </span>
      <span v-if="showTraffic" class="agent-table__col-traffic">{{ t('agents.table.colTraffic') }}</span>
      <ListSortButton
        v-if="sortField && !selectable"
        class="agent-table__col-services"
        field="services_count"
        :label="t('agents.table.colServices')"
        :sort="sortField"
        :order="sortOrder"
        data-testid="agents-sort-services"
        @sort="onSort"
      />
      <span v-else class="agent-table__col-services">{{ t('agents.table.colServices') }}</span>
    </template>

    <li
      v-for="row in rows"
      :key="row.agent.id"
      class="agent-table__row resource-row"
      :inert="busy"
      :data-status="row.status"
      :class="{ 'is-selected': selectable && isSelected(row.agent) }"
      :data-testid="`agent-row-${row.agent.id}`"
    >
      <component
        :is="selectable ? 'label' : clickable ? 'button' : 'div'"
        class="agent-table__content"
        :type="!selectable && clickable ? 'button' : undefined"
        :title="selectable && !canDelete(row.agent) ? t('agents.page.localNodeCannotDelete') : undefined"
        @click="!selectable && clickable && $emit('click', row.agent)"
      >
        <input
          v-if="selectable"
          type="checkbox"
          class="agent-table__checkbox"
          :checked="isSelected(row.agent)"
          :disabled="!canDelete(row.agent)"
          :aria-label="canDelete(row.agent) ? t('agents.table.selectRowAria', { name: row.name }) : t('agents.page.localNodeCannotDelete')"
          data-testid="resource-row-select"
          @change="$emit('select', row.agent)"
        />

        <!-- Col 1: Identity (Name, Endpoint, Local badge, Tags) -->
        <span class="agent-table__identity">
          <AgentPlatformMark class="agent-table__platform" :agent="row.agent" />
          <span class="agent-table__name-line">
            <span class="agent-table__name" :title="row.name">{{ row.name }}</span>
            <span v-if="row.agent.is_local" class="agent-table__local">{{ t('agents.table.localBadge') }}</span>
          </span>
          <span v-if="row.endpoint.primary !== '—' || row.tags.length" class="agent-table__address" :title="row.endpoint.full">
            <span v-if="row.endpoint.primary !== '—'" class="agent-table__endpoint">{{ row.endpoint.primary }}</span>
            <span v-if="row.endpoint.extraCount" class="agent-table__extra">+{{ row.endpoint.extraCount }}</span>
            <span v-if="row.tags.length" class="agent-table__tags">
              <span v-for="tag in row.tags.slice(0, 2)" :key="tag" class="agent-table__tag">{{ tag }}</span>
              <span v-if="row.tags.length > 2" class="agent-table__tag-more">+{{ row.tags.length - 2 }}</span>
            </span>
          </span>
        </span>

        <!-- Col 2: Status & Version -->
        <span class="agent-table__status">
          <span class="agent-table__status-top">
            <AgentStatusBadge :agent="row.agent" />
            <span
              v-if="row.needsUpgrade"
              class="agent-table__upgrade"
              :title="t('agents.card.upgradeHint')"
              data-testid="agent-table-needs-upgrade"
            >{{ t('agents.status.needsUpgrade') }}</span>
          </span>
          <span v-if="row.offline" class="agent-table__time" :title="row.agent.last_seen_at || undefined" data-testid="agent-table-last-seen">{{ row.lastSeen }}</span>
          <span v-else-if="row.version" class="agent-table__version" data-testid="agent-table-version">{{ row.version }}</span>
        </span>

        <!-- Col 3: CPU, memory and disk, one track each so nodes compare downwards -->
        <span class="agent-table__resources" data-testid="agent-table-resources">
          <template v-if="row.resourceBars.length">
            <span
              v-for="bar in row.resourceBars"
              :key="bar.key"
              class="agent-table__meter"
              :data-metric="bar.key"
              :title="bar.title"
              :data-testid="`agent-table-meter-${bar.key}`"
            >
              <span class="agent-table__meter-label">{{ bar.label }}</span>
              <span class="agent-table__meter-track" aria-hidden="true">
                <span
                  class="agent-table__meter-fill"
                  :class="`agent-table__meter-fill--${bar.tone}`"
                  :style="{ width: `${bar.width}%` }"
                />
              </span>
              <span class="agent-table__meter-val" :class="`agent-table__meter-val--${bar.tone}`">{{ bar.display }}</span>
            </span>
          </template>
          <span v-else class="agent-table__muted" data-testid="agent-table-resources-empty">
            {{ row.offline ? '—' : t('agents.table.metricsPending') }}
          </span>
        </span>

        <!-- Col 4: Cycle Traffic & Quota -->
        <span v-if="showTraffic" class="agent-table__traffic" data-testid="agent-table-traffic">
          <template v-if="row.traffic">
            <span class="agent-table__traffic-head">
              <span class="agent-table__traffic-used">{{ row.traffic.usedLabel }}</span>
              <span v-if="row.traffic.blocked" class="agent-table__traffic-blocked">{{ t('agents.table.quotaBlocked') }}</span>
              <span v-else-if="row.traffic.quotaLabel" class="agent-table__traffic-quota">/ {{ row.traffic.quotaLabel }}</span>
              <span v-else class="agent-table__traffic-quota">{{ t('agents.table.unlimitedShort') }}</span>
            </span>
            <span v-if="row.traffic.hasQuota" class="agent-table__quota-track" aria-hidden="true">
              <span
                class="agent-table__quota-fill"
                :class="`agent-table__meter-fill--${row.traffic.tone}`"
                :style="{ width: `${row.traffic.percentWidth}%` }"
              />
            </span>
          </template>
          <span v-else class="agent-table__muted">—</span>
        </span>

        <!-- Col 5: Services -->
        <span class="agent-table__services" :title="row.services.detail" data-testid="agent-table-services">
          <span class="agent-table__services-count" aria-hidden="true">
            {{ row.services.total }}<span class="agent-table__unit">{{ t('agents.table.servicesUnit') }}</span>
          </span>
          <span class="visually-hidden">{{ row.services.detail }}</span>
        </span>
      </component>

      <AgentRowActions
        v-if="showActions && !selectable"
        :agent="row.agent"
        @rename="emit('rename', $event)"
        @upgrade="emit('upgrade', $event)"
        @delete="emit('delete', $event)"
      />
    </li>
  </ResourceList>
</template>

<script setup>
import { computed } from 'vue'
import AgentStatusBadge from './AgentStatusBadge.vue'
import AgentPlatformMark from './agent/AgentPlatformMark.vue'
import ListSortButton from './common/ListSortButton.vue'
import AgentRowActions from './agent/AgentRowActions.vue'
import ResourceList from './base/ResourceList.vue'
import { canDeleteAgent as canDelete, getAgentEndpointDisplay, getAgentStatus, timeAgoLong } from '../utils/agentHelpers.js'
import { barTone, bytesPair, clamp, cpuUsage } from '../utils/agentMetrics.js'
import { agentTrafficInfo, agentVersionLabel } from './agent/agentPresentation.js'
import {
  getAgentPortServiceCount,
  getAgentTotalServiceCount,
  getAgentWebServiceCount,
  isAgentNeedsUpgrade,
} from './agent/agentUpgrade.js'
import { useI18n } from '../i18n/index.js'

const props = defineProps({
  agents: { type: Array, default: () => [] },
  trafficSummaries: { type: Object, default: () => ({}) },
  showTraffic: { type: Boolean, default: true },
  showActions: { type: Boolean, default: true },
  clickable: { type: Boolean, default: false },
  busy: Boolean,
  sortField: { type: String, default: '' },
  sortOrder: { type: String, default: 'desc' },
  selectable: { type: Boolean, default: false },
  selectedKeys: { type: [Object, Array], default: () => new Set() },
  allSelected: { type: Boolean, default: false },
  indeterminate: { type: Boolean, default: false },
})

const emit = defineEmits(['click', 'rename', 'delete', 'select', 'select-all', 'sort', 'upgrade'])
const onSort = (field, order) => emit('sort', field, order)

const { t } = useI18n()

function hasMetric(val) {
  return val !== null && val !== undefined && val !== '' && Number.isFinite(Number(val))
}

function formatPctInt(val) {
  if (!hasMetric(val)) return '—'
  return `${Math.round(Number(val))}%`
}

function buildResourceBars(agent, offline) {
  if (offline) return []
  const metrics = agent.monitor?.metrics || agent.metrics
  if (!metrics) return []
  const hasCpu = hasMetric(metrics.cpu_usage_percent)
  const hasMem = hasMetric(metrics.memory_usage_percent)
  const hasDisk = hasMetric(metrics.disk_usage_percent)
  if (!hasCpu && !hasMem && !hasDisk) return []

  return [
    {
      key: 'cpu',
      label: t('agents.table.cpuShort'),
      width: clamp(metrics.cpu_usage_percent),
      tone: barTone(metrics.cpu_usage_percent),
      display: formatPctInt(metrics.cpu_usage_percent),
      title: `${t('agents.card.cpu')}: ${cpuUsage(metrics)}`,
    },
    {
      key: 'mem',
      label: t('agents.table.memShort'),
      width: clamp(metrics.memory_usage_percent),
      tone: barTone(metrics.memory_usage_percent),
      display: formatPctInt(metrics.memory_usage_percent),
      title: `${t('agents.card.memory')}: ${bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes)}`,
    },
    {
      key: 'disk',
      label: t('agents.table.diskShort'),
      width: clamp(metrics.disk_usage_percent),
      tone: barTone(metrics.disk_usage_percent),
      display: formatPctInt(metrics.disk_usage_percent),
      title: `${t('agents.card.disk')}: ${bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes)}`,
    },
  ]
}

const rows = computed(() => props.agents.map((agent) => {
  const status = getAgentStatus(agent)
  const offline = status === 'offline'
  const tags = Array.isArray(agent.tags) ? agent.tags.filter(Boolean) : []
  return {
    agent,
    name: agent.name || agent.id || t('agents.page.unnamed'),
    endpoint: getAgentEndpointDisplay(agent),
    tags,
    status,
    offline,
    needsUpgrade: isAgentNeedsUpgrade(agent),
    version: agentVersionLabel(agent, t),
    lastSeen: lastSeenText(agent.last_seen_at),
    resourceBars: buildResourceBars(agent, offline),
    traffic: props.showTraffic ? agentTrafficInfo(props.trafficSummaries?.[String(agent.id)]) : null,
    services: {
      total: getAgentTotalServiceCount(agent),
      detail: t('agents.card.servicesSummary', {
        web: getAgentWebServiceCount(agent),
        port: getAgentPortServiceCount(agent),
      }),
    },
  }
}))

function lastSeenText(value) {
  const time = timeAgoLong(value)
  return time === '—' ? t('agents.card.neverReported') : t('agents.card.lastOnline', { time })
}

function isSelected(agent) {
  const key = String(agent.id)
  if (props.selectedKeys instanceof Set) return props.selectedKeys.has(key)
  return Array.isArray(props.selectedKeys) && props.selectedKeys.includes(key)
}
</script>

<style scoped>
.agent-table {
  container-type: inline-size;
  container-name: agent-table;
  --columns: minmax(12rem, 1.5fr) minmax(8rem, 0.85fr) minmax(14rem, 1.5fr) minmax(8.5rem, 0.95fr) 4.5rem;
  --action: 0px;
}

.agent-table--no-traffic {
  --columns: minmax(14rem, 1.5fr) minmax(9rem, 1fr) minmax(15rem, 1.6fr) 5rem;
}

.agent-table--actions { --action: 2.25rem; }

.agent-table__col-services.list-sort { justify-self: end; }
.agent-table__col-services,
.agent-table__services {
  text-align: right;
}

.agent-table :deep(.resource-list__header),
.agent-table__content {
  display: grid;
  grid-template-columns: var(--columns);
  column-gap: var(--space-4);
  align-items: center;
  text-align: left;
  min-width: 0;
}

.agent-table :deep(.resource-list__header) {
  padding-right: calc(var(--resource-row-px, var(--space-4)) + var(--action));
}

.agent-table__row {
  display: flex;
  align-items: center;
  padding-inline: var(--resource-row-px, var(--space-4));
  transition: background-color var(--duration-fast) var(--ease-default);
}

.agent-table__row > :last-child:not(.agent-table__content) {
  width: var(--action);
  display: inline-flex;
  justify-content: flex-end;
  flex-shrink: 0;
}

.agent-table__content {
  flex: 1;
  background: transparent;
  border: 0;
  padding: var(--space-2-5) 0;
  box-sizing: border-box;
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.45;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  position: relative;
}

button.agent-table__content,
label.agent-table__content,
.agent-table__select-all { cursor: pointer; }
label.agent-table__content:has(:disabled) { cursor: not-allowed; }

@media (hover: hover) {
  .agent-table__row:hover {
    background: var(--color-bg-subtle);
  }
  button.agent-table__content:hover .agent-table__name { color: var(--color-primary); }
}

.agent-table__row.is-selected {
  background: var(--color-primary-50);
}

.agent-table__content:focus-visible {
  outline: 2px solid var(--color-focus-ring);
  outline-offset: -2px;
  border-radius: var(--radius-sm);
}

.agent-table__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: inherit;
}

.agent-table__select-all { display: flex; gap: var(--space-3); align-items: center; }
.agent-table__content > .agent-table__checkbox { position: absolute; left: 0; }
.agent-table--bulk .agent-table__identity { padding-left: var(--space-7); }

/* Col 1: Identity */
.agent-table__identity {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 3px var(--space-2-5);
  min-width: 0;
}
.agent-table__platform { grid-row: 1 / span 2; align-self: center; }
.agent-table__name-line:last-child { grid-row: 1 / span 2; align-self: center; }
.agent-table__row[data-status="offline"] .agent-table__platform {
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
}
.agent-table__row[data-status="failed"] {
  box-shadow: inset 3px 0 0 var(--color-danger-solid);
}
.agent-table__name-line { display: flex; align-items: center; gap: var(--space-1-5); min-width: 0; }
.agent-table__name,
.agent-table__endpoint { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.agent-table__name {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
}
.agent-table__local {
  display: inline-flex;
  align-items: center;
  padding: 0 0.375rem;
  height: 1.125rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-default);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
  flex-shrink: 0;
}
.agent-table__address {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
.agent-table__endpoint { font-family: var(--font-mono); }
.agent-table__extra { font-family: var(--font-mono); color: var(--color-text-muted); }
.agent-table__tags { display: inline-flex; align-items: center; gap: 4px; min-width: 0; }
.agent-table__tag {
  max-width: 10rem;
  overflow: hidden;
  text-overflow: ellipsis;
  padding: 0 0.375rem;
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-size: 0.6875rem;
  line-height: 1.45;
  white-space: nowrap;
}
.agent-table__tag-more {
  color: var(--color-text-muted);
  font-size: 0.6875rem;
}

/* Col 2: Status & Version */
.agent-table__status { display: grid; gap: 3px; min-width: 0; }
.agent-table__status-top { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1-5); }
.agent-table__time { color: var(--color-text-tertiary); font-size: var(--text-xs); }
.agent-table__version {
  overflow-wrap: anywhere;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}
.agent-table__upgrade {
  display: inline-flex;
  align-items: center;
  padding: 0.0625rem 0.4375rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-warning-border);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
}

/* Col 3: value over a thin bar, three comparable tracks */
.agent-table__col-resources,
.agent-table__resources {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4);
  min-width: 0;
}
.agent-table__resources > .agent-table__muted { grid-column: 1 / -1; }
.agent-table__meter {
  display: grid;
  gap: 5px;
  min-width: 0;
  line-height: 1.2;
}
.agent-table__meter-label {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
.agent-table__meter-val { order: -1; }
.agent-table__meter-track,
.agent-table__quota-track {
  position: relative;
  display: block;
  height: 5px;
  border-radius: var(--radius-full);
  background: var(--color-meter-track);
  overflow: hidden;
}
.agent-table__meter-fill,
.agent-table__quota-fill {
  display: block;
  height: 100%;
  border-radius: inherit;
  transition: width var(--duration-normal) var(--ease-default);
}
/* Precision solid telemetry fills: theme accent normally, amber >=75%, rose >=85%. */
.agent-table__meter-fill--primary,
.agent-table__meter-fill--success { background: var(--color-primary); }
.agent-table__meter-fill--warning { background: var(--color-warning-solid); }
.agent-table__meter-fill--danger { background: var(--color-danger-solid); }
.agent-table__meter-fill--neutral { background: var(--color-text-muted); }

.agent-table__meter-val {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
  white-space: nowrap;
}
.agent-table__meter-val--warning { color: var(--color-warning-text); font-weight: var(--font-medium); }
.agent-table__meter-val--danger { color: var(--color-danger-text); font-weight: var(--font-semibold); }

/* Col 4: Cycle Traffic */
.agent-table__traffic {
  display: grid;
  gap: 5px;
  min-width: 0;
}
.agent-table__traffic-head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 2px var(--space-1);
  min-width: 0;
}
.agent-table__traffic-used {
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.agent-table__traffic-quota {
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  white-space: nowrap;
}
.agent-table__traffic-blocked {
  padding: 0 0.4375rem;
  border-radius: var(--radius-full);
  border: 1px solid var(--color-danger-border);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

.agent-table__muted {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

/* Col 5: Services */
.agent-table__services-count {
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.agent-table__unit { display: none; }

/* Tablet breakpoint: tighten column tracks on descendants of the query container.
   Min track sum (33.25rem) + gaps (3rem) + padding/action (4.25rem) = 40.5rem < 46rem. */
@container agent-table (max-width: 58rem) {
  .agent-table :deep(.resource-list__header),
  .agent-table__content {
    --columns: minmax(8.5rem, 1.25fr) minmax(6rem, 0.85fr) minmax(9rem, 1.2fr) minmax(6.5rem, 0.9fr) 4.125rem;
    column-gap: var(--space-3);
  }
  .agent-table--no-traffic :deep(.resource-list__header),
  .agent-table--no-traffic .agent-table__content {
    --columns: minmax(9.5rem, 1.4fr) minmax(6.5rem, 0.95fr) minmax(9.5rem, 1.25fr) 3.75rem;
  }
  .agent-table__col-resources,
  .agent-table__resources { gap: var(--space-2-5); }
  .agent-table__platform { display: none; }
  .agent-table__identity { grid-template-columns: minmax(0, 1fr); }
}

/* Mobile / narrow tablet breakpoint: clean stacked card layout inside ResourceList */
@container agent-table (max-width: 46rem) {
  .agent-table :deep(.resource-list__header:not(:has(label))) { display: none; }
  .agent-table :deep(.resource-list__header:not(:has(label)) + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .agent-table :deep(.resource-list__header > span) { display: none; }
  .agent-table__address { column-gap: var(--space-1); row-gap: 3px; }
  .agent-table__name-line { flex-wrap: wrap; row-gap: 3px; }
  .agent-table__name, .agent-table__endpoint {
    white-space: normal;
    overflow-wrap: anywhere;
    text-overflow: clip;
  }
  .agent-table__name { font-size: var(--text-base); }
  .agent-table__status { max-width: min(9rem, 32cqi); text-align: right; }
  .agent-table__time { overflow-wrap: anywhere; }
  .agent-table__content {
    grid-template-columns: minmax(0, 1fr) auto;
    row-gap: var(--space-2);
    column-gap: var(--space-3);
    padding: var(--space-3) 0;
  }
  .agent-table--bulk .agent-table__content { padding-left: var(--space-7); }
  .agent-table--bulk .agent-table__identity { padding-left: 0; }
  .agent-table__identity { grid-column: 1; grid-row: 1; }
  .agent-table__status { grid-column: 2; grid-row: 1; justify-items: end; align-self: start; }
  .agent-table__status-top { justify-content: flex-end; }
  .agent-table__resources {
    grid-column: 1 / -1;
    grid-row: 2;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-4);
  }
  .agent-table__row[data-status="offline"] .agent-table__resources { display: none; }
  .agent-table__row[data-status="offline"] :is(.agent-table__traffic, .agent-table__services) { grid-row: 2; }
  .agent-table__meter { grid-template-columns: auto minmax(0, 1fr); }
  .agent-table__meter-label {
    position: static;
    width: auto;
    height: auto;
    clip-path: none;
    color: var(--color-text-tertiary);
    font-size: var(--text-xs);
  }
  .agent-table__meter-val { order: 0; text-align: right; font-size: var(--text-xs); }
  .agent-table__meter-track { order: 1; grid-column: 1 / -1; }
  .agent-table__traffic {
    grid-column: 1;
    grid-row: 3;
  }
  .agent-table__services {
    grid-column: 2;
    grid-row: 3;
    text-align: right;
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    align-self: center;
  }
  .agent-table--no-traffic .agent-table__services {
    grid-column: 1 / -1;
    text-align: left;
  }
  .agent-table__services-count { font-size: var(--text-xs); color: var(--color-text-secondary); }
  .agent-table__unit { display: inline; margin-left: 0.25em; font-family: var(--font-sans); }
  .agent-table__row > :last-child:not(.agent-table__content) {
    align-self: start;
    margin-top: var(--space-2);
  }
}
</style>
