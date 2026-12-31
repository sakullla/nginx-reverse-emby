<template>
  <li
    class="svc-row"
    :class="{
      'svc-row--clickable': !selectable,
      'svc-row--selectable': selectable,
      'svc-row--selected': selected,
      'svc-row--inspected': inspected,
      'svc-row--muted': service.enabled === false,
      'svc-row--deleting': service.status === 'deleting'
    }"
    :data-testid="`service-row-${service.id}`"
    @mousedown.shift="onRangeMouseDown"
    @click="onItemClick"
  >
    <label v-if="selectable" class="svc-row__select">
      <input
        type="checkbox"
        class="svc-row__checkbox"
        :checked="selected"
        :aria-label="t('ui.table.selectRow', { name: displayName })"
        data-testid="resource-row-select"
        @click="rememberSelectionModifier"
        @change="toggleCheckbox"
      />
    </label>

    <!-- Name + access address. The copy action stays available on touchscreens. -->
    <div class="svc-row__main">
      <div class="svc-row__title-line">
        <RouterLink class="svc-row__name" :to="detailRoute" :title="displayName" data-testid="resource-row-title">
          <span class="svc-row__name-text"><template v-for="(part, idx) in breakableUrl(displayName)" :key="idx"><wbr v-if="idx" />{{ part }}</template></span>
        </RouterLink>
        <ServiceTagList :service="service" @select="$emit('select-tag', $event)" />
      </div>
      <ServiceEntryAddress :service="service" :agents="entryAgents" />
    </div>

    <!-- Status -->
    <span class="svc-row__status" data-testid="service-row-status">
      <ServiceStatusBadge :service="service" size="sm" :show-cutover="false" />
    </span>

    <div class="svc-row__facts" :class="{ 'svc-row__facts--open': factsOpen }">
      <!-- Phones only: cycle traffic, opens the rest of the row -->
      <button
        type="button"
        class="svc-row__more"
        :aria-expanded="factsOpen"
        :aria-controls="factsIds"
        :aria-label="factsLabel"
        data-testid="service-row-more"
        @click.stop="factsOpen = !factsOpen"
      >
        <span v-if="trafficStatsEnabled && traffic && !factsOpen" :title="trafficTitle">{{ formatBytes(traffic.usedBytes) }}</span>
        <span :class="factsOpen ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>

      <!-- Entry node to backend, then the reason for a problem or a wait -->
      <div class="svc-row__route">
        <div :id="`service-route-${service.id}`" class="svc-row__target" :title="backendTitle">
          <span v-if="showRouteInfo" class="svc-row__cell svc-row__node" data-testid="service-row-route">
            <span class="svc-row__cell-label">{{ t('serviceCenter.fields.entryNode') }}</span>
            <ServiceRouteNodes
              :service="service"
              :agents="entryAgents"
              :hops="routeHops"
              @select-node="$emit('select-node', $event)"
              @select-via="$emit('select-via', $event)"
            />
            <span class="svc-row__onward">
              <span v-if="pathBadge.relay" class="svc-row__path" :class="{ 'svc-row__path--named': hasSecondNode }" data-testid="service-row-path">{{ pathBadge.label }}</span>
              <ServiceRouteLine :hop="backendHop" />
            </span>
          </span>
          <span class="svc-row__cell" data-testid="service-row-backend">
            <span class="svc-row__cell-label">{{ t('serviceCenter.fields.backends') }}</span>
            <span class="svc-row__mono">
              <template v-for="(segment, index) in backendSegments" :key="index">
                <span v-if="index > 0" class="svc-row__sep" aria-hidden="true"> · </span>
                <span
                  :class="segment.tone !== 'neutral' ? `svc-row__backend--${segment.tone}` : undefined"
                  :data-tone="segment.tone !== 'neutral' ? segment.tone : undefined"
                >
                  <span v-if="schemeOf(segment.text)" class="svc-row__scheme">{{ schemeOf(segment.text) }}</span>
                  <template v-for="(part, idx) in breakableUrl(segment.text.slice(schemeOf(segment.text).length))" :key="idx"><wbr v-if="idx" />{{ part }}</template>
                </span>
              </template>
            </span>
          </span>
        </div>
        <ServiceNotices :notices="notices" :retrying="retrying" @action="$emit($event, service)" />
      </div>

      <!-- Cycle traffic -->
      <span
        v-if="trafficStatsEnabled"
        :id="`service-traffic-${service.id}`"
        class="svc-row__cell svc-row__traffic"
        :class="{ 'svc-row__traffic--empty': !traffic }"
        data-testid="service-row-traffic"
      >
        <span class="svc-row__cell-label">{{ t('serviceCenter.fields.cycleTraffic') }}</span>
        <ServiceTrafficValue
          :traffic="traffic"
          :peak="trafficPeak"
          :title="trafficTitle"
          :name="displayName"
          @open="$emit('open-traffic', service)"
        />
      </span>
    </div>

    <!-- Quick inspect + switch + menu -->
    <span class="svc-row__actions" data-testid="resource-row-actions">
      <button
        type="button"
        class="svc-row__inspect"
        :class="{ 'svc-row__inspect--active': inspected }"
        :aria-pressed="inspected ? 'true' : 'false'"
        :title="t('serviceCenter.actions.quickInspect')"
        :aria-label="t('serviceCenter.actions.quickInspectFor', { name: displayName })"
        data-testid="service-row-inspect"
        @click.stop="$emit('inspect', service)"
      >
        <span class="i-ph-sidebar-simple" aria-hidden="true"></span>
      </button>
      <BaseSwitch
        v-if="service.status !== 'deleting'"
        :model-value="service.enabled === true"
        size="sm"
        :disabled="toggling"
        :aria-label="t('serviceCenter.actions.toggleEnabled', { name: displayName })"
        data-testid="service-row-toggle"
        @update:model-value="$emit('toggle-enabled', service, $event)"
      />
      <BaseMenu
        :items="menuItems"
        variant="icon"
        :aria-label="t('serviceCenter.actions.moreFor', { name: displayName })"
        align="end"
        @select="handleMenuSelect"
      />
    </span>
  </li>
</template>

<script setup>
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseMenu, BaseSwitch } from '../../base'
import { formatBytes } from '../../../utils/trafficStats.js'
import ServiceRouteLine from './ServiceRouteLine.vue'
import ServiceRouteNodes from './ServiceRouteNodes.vue'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import ServiceEntryAddress from './ServiceEntryAddress.vue'
import ServiceTrafficValue from './ServiceTrafficValue.vue'
import ServiceNotices from './ServiceNotices.vue'
import ServiceTagList from './ServiceTagList.vue'
import { serviceListItemEvents, serviceListItemProps, useServiceListItem } from './useServiceListItem.js'

const props = defineProps({
  ...serviceListItemProps,
  inspected: { type: Boolean, default: false }
})
const emit = defineEmits(serviceListItemEvents)
const {
  t, detailRoute, displayName, pathBadge, backendSegments, backendTitle, notices, traffic,
  showRouteInfo, routeHops, backendHop, trafficTitle, menuItems, handleMenuSelect,
  onItemClick, onRangeMouseDown, rememberSelectionModifier, toggleCheckbox
} = useServiceListItem(props, emit)

const schemeOf = (text) => /^https?:\/\//i.exec(text)?.[0] || ''
const hasSecondNode = computed(() => Boolean(props.service.service_agent_id) && props.service.service_agent_id !== props.service.entry_agent_id)

const factsOpen = ref(false)
const factsIds = computed(() => [
  `service-route-${props.service.id}`,
  ...(props.trafficStatsEnabled ? [`service-traffic-${props.service.id}`] : [])
].join(' '))
const factsLabel = computed(() => {
  const label = t('serviceCenter.guide.toggleFacts', { name: displayName.value })
  return props.trafficStatsEnabled && traffic.value
    ? [label, t('serviceCenter.fields.cycleTraffic'), formatBytes(traffic.value.usedBytes)].join(' · ')
    : label
})
</script>

<style scoped>
/* The column template is shared with the list header, including the optional
   traffic and multi-select columns. Rows remain ordinary links and buttons. */
.svc-row {
  position: relative;
  display: grid;
  grid-template-columns: var(--svc-cols);
  align-items: center;
  column-gap: var(--svc-gap);
  box-sizing: border-box;
  min-height: 3rem;
  min-width: 0;
  padding-inline: var(--resource-row-px, var(--space-4));
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  line-height: 1.125rem;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default);
}

.svc-row--clickable, .svc-row--selectable { cursor: pointer; }
.svc-row--selectable { grid-template-columns: var(--svc-selection) var(--svc-cols); }
.svc-row:last-child {
  border-bottom: 0;
  border-bottom-left-radius: calc(var(--radius-xl) - 1px);
  border-bottom-right-radius: calc(var(--radius-xl) - 1px);
}

.svc-row:hover,
.svc-row:focus-within {
  background: var(--color-bg-hover);
}
.svc-row.svc-row--selected,
.svc-row.svc-row--selected:hover,
.svc-row.svc-row--inspected,
.svc-row.svc-row--inspected:hover {
  background: var(--color-primary-50);
  box-shadow: inset 2.5px 0 0 var(--color-primary);
}
.svc-row--muted .svc-row__name,
.svc-row--deleting .svc-row__name { color: var(--color-text-tertiary); }

.svc-row__select {
  display: grid;
  place-items: center;
  min-height: 2.25rem;
  cursor: pointer;
}

.svc-row__checkbox {
  width: 1rem;
  height: 1rem;
  accent-color: var(--color-primary);
  cursor: pointer;
  margin: 0;
}

.svc-row__main,
.svc-row__status,
.svc-row__route,
.svc-row__target,
.svc-row__cell,
.svc-row__title-line {
  min-width: 0;
}

.svc-row__title-line,
.svc-row__status,
.svc-row__cell {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.svc-row__main { position: relative; }
.svc-row__title-line { position: relative; }
.svc-row__title-line:has(.resource-tags--expanded) { flex-wrap: wrap; }
.svc-row__title-line :deep(.resource-tags--expanded) { flex-basis: 100%; }
.svc-row__title-line :deep(.resource-tags) { flex-shrink: 2; }

.svc-row__name,
.svc-row__mono {
  min-width: 0;
  text-overflow: ellipsis;
  overflow: hidden;
  white-space: nowrap;
}

.svc-row__name {
  min-width: 1.5rem;
  line-height: 1.375rem;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
  border-radius: var(--radius-xs);
}

.svc-row__name wbr { display: none; }

.svc-row__name-text {
  min-width: 0;
  max-width: 100%;
}

.svc-row__name:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-row__status :deep(.svc-status), .svc-row__status :deep(.status-pill) {
  min-width: 0;
  max-width: 100%;
}

/* A list of pulsing rows distracts; the ring already says "in progress". */
.svc-row__status :deep(.status-pill--pulse .status-pill__mark) { animation: none; }

.svc-row__more {
  border: 0;
  background: transparent;
  color: inherit;
  cursor: pointer;
  padding: 0;
  border-radius: var(--radius-sm);
  font: inherit;
  text-align: left;
}

.svc-row__facts { display: contents; }

.svc-row__more,
.svc-row__cell-label { display: none; }

.svc-row__mono {
  font-family: var(--font-mono);
}

.svc-row__backend--danger {
  display: inline-flex;
  align-items: center;
  padding: 0 0.3125rem;
  border-radius: var(--radius-xs);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-weight: var(--font-semibold);
}

.svc-row__backend--warning {
  display: inline-flex;
  align-items: center;
  padding: 0 0.3125rem;
  border-radius: var(--radius-xs);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-weight: var(--font-semibold);
}

/* Nodes and backend share a line while they fit. */
.svc-row__target {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 var(--space-1-5);
}

.svc-row__node { flex-wrap: wrap; }
.svc-row__onward {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
}

.svc-row__path {
  flex-shrink: 0;
  white-space: nowrap;
}

.svc-row__path {
  display: inline-flex;
  align-items: center;
  height: 1.125rem;
  padding: 0 0.375rem;
  border-radius: var(--radius-xs);
  border: 0;
  background: var(--color-bg-sunken);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1;
}

.svc-row__traffic {
  justify-content: flex-end;
  white-space: nowrap;
  flex-shrink: 0;
}

.svc-row__actions {
  display: flex;
  align-items: center;
  justify-self: end;
  gap: var(--space-1);
}

.svc-row__inspect {
  display: inline-grid;
  place-items: center;
  width: 1.75rem;
  height: 1.75rem;
  padding: 0;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 1.0625rem;
  cursor: pointer;
  transition:
    opacity var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}

.svc-row__inspect:hover,
.svc-row__inspect:focus-visible,
.svc-row__inspect--active {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border-color: transparent;
}

.svc-row__inspect:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-row__actions :deep(.base-menu__trigger) {
  display: inline-grid;
  place-items: center;
  width: 2rem;
  min-height: 2rem;
  height: 2rem;
  padding: 0;
  color: var(--color-text-tertiary);
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  font-size: 1rem;
  cursor: pointer;
}

.svc-row__actions :deep(.base-menu__trigger:hover),
.svc-row__actions :deep(.base-menu__trigger--open) {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

@container svc-list (width > 38rem) {
  /* The Relay badge may continue on the line of the backend. */
  .svc-row__node { display: contents; }
  .svc-row__mono {
    display: -webkit-box;
    white-space: normal;
    overflow-wrap: break-word;
    word-break: normal;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-height: 1.3;
  }
}

/* Where the panel can dock (see ServicesListPage), the route and each reason
   take one line at every list width. Rows then keep their height when the
   panel opens. The title and the panel hold the complete text. */
@media (min-width: 1200px) and (min-height: 520px) {
  @container svc-list (width > 38rem) {
    .svc-row__target { flex-wrap: nowrap; }
    .svc-row__onward { flex: none; }
    /* The backend gives way before the node names do. */
    .svc-row__target > .svc-row__cell:last-child { flex: 0 1000 auto; min-width: 5rem; }
    .svc-row__mono { display: block; white-space: nowrap; }
    /* A wbr breaks the line even with nowrap. */
    .svc-row__mono wbr { display: none; }
  }
  @container svc-list (38rem < width < 60rem) {
    /* The line between two nodes already shows the Relay hop. */
    .svc-row__path--named { display: none; }
  }
  @container svc-list (38rem < width < 49rem) {
    .svc-row__target { --route-line-width: 1rem; column-gap: var(--space-1); }
    .svc-row__onward { gap: var(--space-1); }
    .svc-row__target :deep(.route-nodes__name) { max-width: 6.5rem; }
    .svc-row__target > .svc-row__cell:last-child { min-width: 2rem; }
    .svc-row__scheme { display: none; }
  }
}

@container svc-list (38rem < width < 49rem) {
  .svc-row__inspect { display: none; }
}

/* On phones the headline carries service state, and the next line pairs the
   access address with cycle use, then the reason for a problem. The disclosure
   reveals entry node, backend, tags and extended addresses. */
@container svc-list (max-width: 38rem) {
  .svc-row {
    --svc-mobile: [start] minmax(0, 1fr) [state] auto [actions] auto;
    grid-template-columns: var(--svc-mobile);
    column-gap: var(--space-2);
    padding: var(--space-2) var(--resource-row-px, var(--space-3-5));
    font-size: var(--text-sm);
  }
  .svc-row:first-child {
    border-top-left-radius: calc(var(--radius-xl) - 1px);
    border-top-right-radius: calc(var(--radius-xl) - 1px);
  }
  .svc-row--selectable { grid-template-columns: var(--svc-selection) var(--svc-mobile); }
  .svc-row__main, .svc-row__title-line, .svc-row__route { display: contents; }
  .svc-row__select { grid-column: check; grid-row: 1; }
  .svc-row__status { grid-column: state; grid-row: 1; max-width: 7.25rem; }
  .svc-row__status :deep(.status-pill__label) { white-space: normal; }
  .svc-row__actions { grid-column: actions; grid-row: 1; gap: var(--space-1); }
  .svc-row__inspect { width: 2rem; height: 2rem; color: var(--color-text-tertiary); }
  .svc-row__actions :deep(.base-menu__trigger) { width: 2.125rem; min-height: 2.125rem; }
  .svc-row__name {
    grid-column: start;
    grid-row: 1;
    justify-self: start;
    display: flex;
    align-items: center;
    min-width: 0;
    max-width: 100%;
    min-height: 2.125rem;
    font-size: var(--text-base);
    line-height: 1.25rem;
    white-space: normal;
    overflow-wrap: break-word;
    word-break: normal;
  }
  .svc-row__name wbr { display: inline; }

  .svc-row :deep(.entry-address) { grid-column: start / actions; grid-row: 2; }
  .svc-row__more {
    grid-column: actions;
    grid-row: 2;
    display: inline-flex;
    align-items: center;
    justify-content: flex-end;
    justify-self: end;
    gap: var(--space-1);
    min-width: 2.5rem;
    min-height: 2.5rem;
    color: var(--color-text-secondary);
    font-size: var(--text-xs);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .svc-row__more:is(:hover, :focus-visible, [aria-expanded="true"]) { color: var(--color-primary); }
  .svc-row__more > span:last-child { font-size: 0.9375rem; }
  .svc-row:has(.svc-row__facts--open) :deep(.entry-address__text) {
    -webkit-line-clamp: unset;
  }
  .svc-row :deep(.svc-notices) { grid-column: start / -1; grid-row: 4; }

  .svc-row__title-line :deep(.resource-tags) { display: none; }
  .svc-row:has(.svc-row__facts--open) .svc-row__title-line :deep(.resource-tags) {
    grid-column: start / -1;
    grid-row: 6;
    display: flex;
    flex-wrap: wrap;
    margin-left: calc(var(--space-1-5) * -1);
  }

  .svc-row__target,
  .svc-row__traffic { display: none; }
  .svc-row__facts--open .svc-row__target {
    grid-column: start / -1;
    grid-row: 3;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  .svc-row__facts--open .svc-row__traffic:not(.svc-row__traffic--empty) {
    grid-column: start / -1;
    grid-row: 5;
    display: flex;
  }
  .svc-row__cell {
    min-height: 1.75rem;
    line-height: 1.25rem;
    font-size: var(--text-xs);
    justify-content: flex-start;
    color: var(--color-text-secondary);
  }
  .svc-row__cell-label {
    display: block;
    width: 30%;
    flex-shrink: 0;
    color: var(--color-text-tertiary);
  }
  .svc-row__onward > :deep(.route-line) { display: none; }
  .svc-row__mono { white-space: normal; overflow-wrap: break-word; word-break: normal; }
}

@media (568px <= width < 1024px) and (max-height: 480px) {
  @container svc-list (max-width: 38rem) {
    .svc-row { padding-block: var(--space-1-5); }
  }
}

@container svc-list (max-width: 22rem) {
  .svc-row { column-gap: var(--space-1); }
  .svc-row__name { font-size: var(--text-sm); }
  .svc-row__actions { gap: var(--space-1); }
  .svc-row__inspect { display: none; }
  .svc-row__status { max-width: 6.25rem; }
  .svc-row__more > span:not(:last-child) { display: none; }
  .svc-row :deep(.entry-address) {
    grid-column: 1 / -1;
    padding-inline-end: 2.5rem;
  }
  .svc-row__cell { flex-wrap: wrap; }
  .svc-row__cell-label { width: 100%; }
}

@container svc-list (38rem < width < 60rem) {
  .svc-row__main {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    column-gap: var(--space-1-5);
    align-items: center;
  }
  .svc-row__title-line { grid-column: 2; }
  /* Tags shown on hover never squeeze the name. */
  .svc-row__name { flex-shrink: 0; max-width: 100%; font-size: var(--text-sm); }
}

@container svc-list (width > 38rem) {
  .svc-row:not(:hover, :focus-within) :deep(.resource-tags:not(.resource-tags--expanded)) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    pointer-events: none;
  }
}

/* Next to the docked panel there is no room for tags: only keyboard focus shows them. */
@container svc-list (38rem < width < 49rem) {
  .svc-row :deep(.resource-tags:not(.resource-tags--expanded, :focus-within)) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    pointer-events: none;
  }
}
</style>
