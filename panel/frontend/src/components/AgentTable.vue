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
      <ListSortButton
        v-if="sortField && !selectable"
        field="status"
        default-order="asc"
        :label="t('agents.table.colStatus')"
        :sort="sortField"
        :order="sortOrder"
        data-testid="agents-sort-status"
        @sort="onSort"
      />
      <span v-else>{{ t('agents.table.colStatus') }}</span>
      <ListSortButton
        v-if="sortField && !selectable"
        field="last_seen_at"
        :label="t('agents.impact.lastSeen')"
        :sort="sortField"
        :order="sortOrder"
        data-testid="agents-sort-last"
        @sort="onSort"
      />
      <span v-else>{{ t('agents.impact.lastSeen') }}</span>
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
        :label="sortField === 'services_count' ? t('agents.filter.sortServicesTotal') : t('agents.impact.services')"
        :title="t('agents.impact.entrySort')"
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
      :class="{ 'is-selected': selectable && isSelected(row.agent), 'agent-table__row--version': row.showVersion }"
      :data-testid="`agent-row-${row.agent.id}`"
    >
      <component
        :is="selectable ? 'label' : 'div'"
        class="agent-table__content"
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
          <component
            :is="clickable && !selectable ? 'button' : 'span'"
            :type="clickable && !selectable ? 'button' : undefined"
            class="agent-table__name-line"
            :aria-label="t('agents.table.viewRowAria', { name: row.name + ' · ' + row.agent.id })"
          >
            <span class="agent-table__name" :title="row.name"><template v-for="(part, idx) in breakableUrl(row.name)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            <span v-if="row.agent.is_local" class="agent-table__local">{{ t('agents.table.localBadge') }}</span>
          </component>
          <span class="agent-table__address" :title="row.duplicate ? [row.agent.id, row.endpoint.full].join(' · ') : row.endpoint.full">
            <span v-if="row.duplicate || row.endpoint.primary === '—'" class="agent-table__endpoint">{{ row.agent.id }}</span>
            <span v-else class="agent-table__endpoint"><template v-for="(part, idx) in breakableUrl(row.endpoint.primary)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
            <span v-if="row.endpoint.extraCount" class="agent-table__extra">+{{ row.endpoint.extraCount }}</span>
            <span v-if="row.tags.length" class="agent-table__tags" :title="row.tags.join(', ')">
              <span v-for="tag in row.tags.slice(0, 2)" :key="tag" class="agent-table__tag">{{ tag }}</span>
              <span v-if="row.tags.length > 2" class="agent-table__tag-more">+{{ row.tags.length - 2 }}</span>
            </span>
          </span>
        </span>

        <!-- Col 2: status, then the reason, last report or version -->
        <span class="agent-table__status">
          <span class="agent-table__status-top">
            <AgentStatusBadge :agent="row.agent" />
            <span v-if="!row.needsUpgrade" class="agent-table__sync" :class="{ 'is-failed': row.offline && row.syncFailed }">{{ row.secondary }}</span>
            <StatusPill
              v-if="row.needsUpgrade"
              status="needs_upgrade"
              :title="t('agents.card.upgradeHint')"
              data-testid="agent-table-needs-upgrade"
            />
          </span>
          <span v-if="row.syncReason" class="agent-table__note" :title="row.agent.last_apply_message" data-testid="agent-table-sync-reason">{{ row.syncReason }}</span>
          <span v-else-if="row.needsUpgrade" class="agent-table__note">{{ row.secondary }}</span>
          <span v-else-if="row.showVersion" class="agent-table__version" data-testid="agent-table-version"><template v-for="(part, idx) in breakableUrl(row.version)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
        </span>

        <span class="agent-table__last" :data-label="t('agents.impact.lastSeen')" :title="row.agent.last_seen_at">
          <span :data-testid="row.offline ? 'agent-table-last-seen' : 'agent-table-heartbeat'">
            {{ row.seen.absolute ? row.seen.relative : t('agents.impact.unknownTime') }}
          </span>
          <time v-if="row.seen.absolute" :datetime="row.agent.last_seen_at">{{ row.seen.absolute }}</time>
        </span>
        <span v-if="row.offline" class="agent-table__offline">
          <span class="i-ph-clock-counter-clockwise" aria-hidden="true"></span>
          {{ row.version || t('agents.impact.stopped') }}
        </span>
        <span v-else class="agent-table__resources" data-testid="agent-table-resources">
          <span
            v-for="bar in row.resourceBars"
            :key="bar.key"
            class="agent-table__meter"
            :data-metric="bar.key"
            :title="bar.title"
            :data-testid="`agent-table-meter-${bar.key}`"
          >
            <span class="agent-table__meter-label">{{ bar.label }}</span>
            <span v-if="bar.measured" class="agent-table__meter-track" aria-hidden="true">
              <span
                class="agent-table__meter-fill"
                :class="`agent-table__meter-fill--${bar.tone}`"
                :style="{ width: `${bar.width}%` }"
              />
            </span>
            <span class="agent-table__meter-val" :class="`agent-table__meter-val--${bar.tone}`">{{ bar.display }}</span>
          </span>
        </span>

        <!-- Col 4: Cycle Traffic & Quota -->
        <span v-if="showTraffic" class="agent-table__traffic" data-testid="agent-table-traffic">
          <template v-if="row.traffic">
            <span class="agent-table__traffic-head">
              <span class="agent-table__traffic-used">{{ row.traffic.usedLabel }}</span>
              <span v-if="row.traffic.blocked" class="agent-table__traffic-blocked"><StatusMark tone="danger" />{{ t('agents.table.quotaBlocked') }}</span>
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

        <component
          :is="clickable && !selectable ? 'button' : 'span'"
          :type="clickable && !selectable ? 'button' : undefined"
          class="agent-table__services"
          :title="row.services.detail"
          :aria-label="t('agents.impact.relatedLabel', { name: row.name, id: row.agent.id, count: row.services.total })"
          data-testid="agent-table-services"
          @click="openServices($event, row.agent)"
        >
          <span class="agent-table__services-count" aria-hidden="true">
            <span class="agent-table__unit">{{ t('agents.impact.services') }}</span>
            {{ row.services.total }}
            <span v-if="clickable && !selectable" class="i-ph-caret-right" aria-hidden="true"></span>
          </span>
          <span v-if="row.services.entry !== null" class="agent-table__entry">{{ t('agents.impact.entry', { count: row.services.entry }) }}</span>
          <span class="visually-hidden">{{ row.services.detail }}</span>
        </component>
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
import { breakableUrl } from '../utils/breakableUrl.js'
import AgentStatusBadge from './AgentStatusBadge.vue'
import AgentPlatformMark from './agent/AgentPlatformMark.vue'
import ListSortButton from './common/ListSortButton.vue'
import AgentRowActions from './agent/AgentRowActions.vue'
import ResourceList from './base/ResourceList.vue'
import StatusMark from './base/StatusMark.vue'
import StatusPill from './base/StatusPill.vue'
import { agentLastSeen, agentSyncLabel, agentSyncStatus, canDeleteAgent as canDelete, duplicateAgentNames, getAgentEndpointDisplay, getAgentStatus, serviceImpactCount, syncFailureReason } from '../utils/agentHelpers.js'
import { barTone, bytesPair, clamp, cpuUsage } from '../utils/agentMetrics.js'
import { agentTrafficInfo, agentVersionLabel } from './agent/agentPresentation.js'
import {
  getAgentPortServiceCount,
  entryServiceCount,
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

const emit = defineEmits(['click', 'rename', 'delete', 'select', 'select-all', 'sort', 'upgrade', 'related'])
const onSort = (field, order) => emit('sort', field, order)

const { t, locale } = useI18n()

function hasMetric(val) {
  return val !== null && val !== undefined && val !== '' && Number.isFinite(Number(val))
}

// One entry per metric. Offline and unreported metrics say so and get no bar;
// a real 0 keeps its bar and "0%".
function resourceBar(key, label, percent, usage, title) {
  const measured = hasMetric(percent)
  const known = usage !== '—'
  return {
    key,
    label,
    measured,
    width: clamp(percent),
    tone: barTone(percent),
    display: measured ? `${Math.round(Number(percent))}%` : known ? usage : t('agents.table.noData'),
    title: known ? `${title}: ${usage}` : undefined,
  }
}

function buildResourceBars(agent, offline) {
  const metrics = (!offline && (agent.monitor?.metrics || agent.metrics)) || {}
  return [
    resourceBar('cpu', t('agents.table.cpuShort'), metrics.cpu_usage_percent, cpuUsage(metrics), t('agents.card.cpu')),
    resourceBar('mem', t('agents.table.memShort'), metrics.memory_usage_percent, bytesPair(metrics.memory_used_bytes, metrics.memory_total_bytes), t('agents.card.memory')),
    resourceBar('disk', t('agents.table.diskShort'), metrics.disk_usage_percent, bytesPair(metrics.disk_used_bytes, metrics.disk_total_bytes), t('agents.card.disk')),
  ]
}

const duplicateNames = computed(() => duplicateAgentNames(props.agents))
const rows = computed(() => props.agents.map((agent) => {
  const status = getAgentStatus(agent)
  const offline = status === 'offline'
  const tags = Array.isArray(agent.tags) ? agent.tags.filter(Boolean) : []
  const version = agentVersionLabel(agent, t)
  const syncFailed = agentSyncStatus(agent) === 'failed'
  const syncReason = syncFailed ? syncFailureReason(agent) : ''
  const entry = entryServiceCount(agent)
  return {
    agent,
    name: agent.name || agent.id || t('agents.page.unnamed'),
    endpoint: getAgentEndpointDisplay(agent),
    tags,
    status,
    offline,
    needsUpgrade: isAgentNeedsUpgrade(agent),
    version,
    showVersion: Boolean(version) && !offline && !syncReason,
    syncReason,
    syncFailed,
    duplicate: duplicateNames.value.has(agent.name),
    secondary: status === 'failed' || status === 'pending' ? t('agents.impact.online') : agentSyncLabel(agent, t),
    seen: agentLastSeen(agent, t, locale.value),
    resourceBars: buildResourceBars(agent, offline),
    traffic: props.showTraffic ? agentTrafficInfo(props.trafficSummaries?.[String(agent.id)]) : null,
    services: {
      total: serviceImpactCount(agent) ?? t('agents.impact.unknown'),
      entry,
      detail: entry === null ? t('agents.impact.unknownCount') : t('agents.card.servicesSummary', {
        web: getAgentWebServiceCount(agent),
        port: getAgentPortServiceCount(agent),
      }),
    },
  }
}))

function openServices(event, agent) {
  if (props.selectable || !props.clickable) return
  event.stopPropagation()
  emit('related', agent)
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
  --columns: minmax(11rem, 1.45fr) minmax(9rem, 1.1fr) minmax(7.5rem, .9fr) minmax(10.5rem, 1.2fr) minmax(7rem, .9fr) 6rem;
  --action: 0px;
}

.agent-table--no-traffic {
  --columns: minmax(10rem, 1.5fr) minmax(9rem, 1fr) minmax(7rem, .9fr) minmax(12rem, 1.6fr) 6rem;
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
  background: var(--color-bg-surface);
  border-bottom: 1px solid var(--color-border-subtle);
  color: var(--color-text-tertiary);
  font-weight: var(--font-medium);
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
  padding: var(--space-2) 0;
  box-sizing: border-box;
  font: inherit;
  font-size: var(--text-sm);
  line-height: 1.45;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  position: relative;
}

button.agent-table__name-line,
.agent-table__content:has(button),
label.agent-table__content,
.agent-table__select-all { cursor: pointer; }
label.agent-table__content:has(:disabled) { cursor: not-allowed; }

@media (hover: hover) {
  .agent-table__row:hover {
    background: var(--color-bg-subtle);
  }
  .agent-table__content:has(button):hover .agent-table__name { color: var(--color-primary); }
}

.agent-table__row.is-selected {
  background: var(--color-primary-50);
}

.agent-table__content:has(.agent-table__name-line:focus-visible) {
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
.agent-table__name-line { display: flex; align-items: center; gap: var(--space-1-5); min-width: 0; }
.agent-table__name,
.agent-table__endpoint { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.agent-table__name wbr,
.agent-table__endpoint wbr { display: none; }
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
  border: 0;
  background: var(--color-bg-sunken);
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
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-xs);
  color: var(--color-text-tertiary);
}
.agent-table__endpoint { font-family: var(--font-mono); }
.agent-table__extra { font-family: var(--font-mono); color: var(--color-text-muted); }
.agent-table__tags { display: inline-flex; flex-shrink: 0; align-items: center; gap: 4px; max-width: 65%; }
.agent-table__tag {
  max-width: 10rem;
  overflow: hidden;
  text-overflow: ellipsis;
  padding: 0 0.375rem;
  border-radius: var(--radius-xs);
  border: 0;
  background: var(--color-bg-sunken);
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
.agent-table__status { display: grid; grid-template-columns: minmax(0, 1fr); gap: 3px; min-width: 0; }
.agent-table__status-top { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1-5); }
.agent-table__note {
  overflow: hidden;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-table__version {
  overflow-wrap: break-word;
  word-break: normal;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-muted);
}

/* Col 3: value over a thin bar, three comparable tracks */
.agent-table__col-resources,
.agent-table__resources {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--space-4);
  min-width: 0;
}
.agent-table__meter {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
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
/* Chart colour normally, warning from 75%, danger from 85%. */
.agent-table__meter-fill--primary,
.agent-table__meter-fill--success { background: var(--color-meter); }
.agent-table__meter-fill--warning { background: var(--color-meter-warning); }
.agent-table__meter-fill--danger { background: var(--color-meter-danger); }

.agent-table__meter-val {
  font-family: var(--font-mono);
  font-size: var(--text-sm);
  font-variant-numeric: tabular-nums;
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agent-table__meter-val--neutral { font-family: var(--font-sans); font-size: var(--text-xs); color: var(--color-text-tertiary); }
.agent-table__meter-val--warning { color: var(--color-warning-text); font-weight: var(--font-medium); }
.agent-table__meter-val--danger { color: var(--color-danger-text); font-weight: var(--font-semibold); }

/* Col 4: Cycle Traffic */
.agent-table__traffic {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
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
  --status-mark-size: 0.5rem;
  display: inline-flex;
  align-items: center;
  gap: 0.1875rem;
  white-space: nowrap;
  padding: 0 0.4375rem;
  border-radius: var(--radius-full);
  border: 0;
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
}

.agent-table__muted {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.agent-table__name-line, .agent-table__services {
  background: none;
  border: 0;
  padding: 0;
  font: inherit;
  text-align: start;
}
.agent-table__services, .agent-table__last {
  display: grid;
  min-width: 0;
  gap: 2px;
  color: var(--color-text-primary);
}
.agent-table__services { justify-items: end; }
button.agent-table__services {
  color: var(--color-primary);
  cursor: pointer;
  min-height: 2.5rem;
  align-content: center;
}
button.agent-table__services:hover .agent-table__services-count { text-decoration: underline; }
.agent-table__services-count, .agent-table__offline {
  display: inline-flex;
  gap: var(--space-1);
  align-items: center;
  overflow-wrap: anywhere;
}
.agent-table__unit { display: none; }
.agent-table__sync, .agent-table__entry, .agent-table__last time, .agent-table__offline {
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
.agent-table__sync.is-failed { color: var(--color-warning-text); }
.agent-table__offline { overflow-wrap: anywhere; }
.agent-table__offline > span { flex-shrink: 0; }
.agent-table__resources { gap: var(--space-3); }

@container agent-table (max-width: 59rem) {
  .agent-table :deep(.resource-list__header),
  .agent-table__content {
    --columns: minmax(8.5rem, 1.25fr) minmax(7rem, 1fr) minmax(6.5rem, .95fr) minmax(7rem, .95fr) 5.5rem;
    column-gap: var(--space-3);
  }
  .agent-table--no-traffic :deep(.resource-list__header),
  .agent-table--no-traffic .agent-table__content {
    --columns: minmax(8rem, 1.4fr) minmax(7rem, 1fr) minmax(7rem, .95fr) 5.5rem;
  }
  .agent-table__col-resources, .agent-table__resources, .agent-table__offline,
  .agent-table__platform { display: none; }
  .agent-table__identity { grid-template-columns: minmax(0, 1fr); }
}

@container agent-table (max-width: 46rem) {
  .agent-table :deep(.resource-list__header:not(:has(label))) { display: none; }
  .agent-table :deep(.resource-list__header:not(:has(label)) + .resource-list__rows) { --resource-list-top-radius: calc(var(--radius-xl) - 1px); }
  .agent-table :deep(.resource-list__header > span) { display: none; }
  .agent-table__address { flex-wrap: wrap; column-gap: var(--space-1); row-gap: 3px; }
  .agent-table__tags { max-width: 100%; }
  .agent-table__name-line { flex-wrap: wrap; row-gap: 3px; }
  .agent-table__name, .agent-table__endpoint {
    white-space: normal;
    overflow-wrap: break-word;
    word-break: normal;
    text-overflow: clip;
  }
  .agent-table__name wbr,
  .agent-table__endpoint wbr {
    display: inline;
  }
  .agent-table__name { font-size: var(--text-base); }
  .agent-table__content {
    grid-template-columns: minmax(0, 1fr) auto;
    row-gap: var(--space-2);
    column-gap: var(--space-3);
    padding: var(--space-3) 0;
  }
  .agent-table--bulk .agent-table__content { padding-left: var(--space-7); }
  .agent-table--bulk .agent-table__identity { padding-left: 0; }
  /* Status and version stay right of the name; a reason or last report gets its own line. */
  .agent-table__identity { grid-column: 1; }
  .agent-table__row--version .agent-table__identity { grid-row: span 2; }
  .agent-table__status { display: contents; }
  .agent-table__status-top { grid-column: 2; justify-content: flex-end; align-self: start; max-width: 8.25rem; }
  .agent-table__version { grid-column: 2; max-width: min(9rem, 32cqi); margin-top: -5px; text-align: right; }
  .agent-table__note { grid-column: 1 / -1; margin-top: -4px; }
  .agent-table__last {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }
  .agent-table__last::before { content: attr(data-label); }
  .agent-table__resources {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--space-4);
  }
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
  .agent-table__traffic { grid-column: 1; }
  .agent-table__services {
    grid-column: 2;
    text-align: right;
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    align-self: center;
  }
  .agent-table--no-traffic .agent-table__services {
    grid-column: 1 / -1;
    text-align: left;
  }
  .agent-table__services-count { font-size: var(--text-sm); }
  .agent-table__unit { display: inline; }
  .agent-table__row > :last-child:not(.agent-table__content) {
    align-self: start;
    margin-top: var(--space-2);
  }
}

/* The touch-sized menu button is taller; keep it level with the status. */
@media (pointer: coarse) {
  @container agent-table (max-width: 46rem) {
    .agent-table__row > :last-child:not(.agent-table__content) { margin-top: 1px; }
  }
}
</style>
