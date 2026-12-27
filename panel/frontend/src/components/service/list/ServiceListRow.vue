<template>
  <li
    class="svc-row"
    :class="{
      'svc-row--selectable': selectable,
      'svc-row--selected': selected,
      'svc-row--muted': service.enabled === false,
      'svc-row--deleting': service.status === 'deleting'
    }"
    :data-testid="`service-row-${service.id}`"
  >
    <label v-if="selectable" class="svc-row__select">
      <input
        type="checkbox"
        class="svc-row__checkbox"
        :checked="selected"
        :aria-label="t('ui.table.selectRow', { name: displayName })"
        data-testid="resource-row-select"
        @change="$emit('toggle-select', service.id)"
      />
    </label>

    <!-- Name + access address (copy / open), tags, attention -->
    <div class="svc-row__main">
      <div class="svc-row__title-line">
        <span class="svc-row__identity">
          <span
            class="svc-row__kind"
            :class="service.kind === 'web' ? 'i-ph-globe-simple' : 'i-ph-plugs-connected'"
            role="img"
            :aria-label="kindLabel"
            :title="kindLabel"
          ></span>
          <RouterLink class="svc-row__name" :to="detailRoute" :title="displayName" data-testid="resource-row-title">{{ displayName }}</RouterLink>
        </span>
        <ServiceTagList :service="service" @select="$emit('select-tag', $event)" />
      </div>
      <ServiceEntryAddress :service="service" :agents="entryAgents" />
      <span
        v-if="attention"
        class="svc-row__notice"
        :class="`svc-row__notice--${attention.tone}`"
        data-testid="service-row-attention"
      >
        <span class="svc-row__notice-text" :title="attention.reason">{{ attention.reason }}</span>
        <RouterLink
          v-if="attention.action?.key === 'upgrade'"
          class="svc-row__notice-action"
          :to="upgradeNodeLink"
          data-testid="service-row-attention-action"
        >{{ attention.action.label }}</RouterLink>
        <RouterLink
          v-else-if="attention.action?.key === 'detail'"
          class="svc-row__notice-action"
          :to="attentionRoute"
          data-testid="service-row-attention-action"
        >{{ attention.action.label }}</RouterLink>
        <button
          v-else-if="attention.action"
          type="button"
          class="svc-row__notice-action"
          :disabled="attention.action.key === 'retry' && retrying"
          data-testid="service-row-attention-action"
          @click="handleAttentionAction"
        >{{ attention.action.key === 'retry' && retrying ? t('serviceCenter.list.retrying') : attention.action.label }}</button>
      </span>
    </div>

    <!-- Status -->
    <span class="svc-row__status" data-testid="service-row-status">
      <ServiceStatusBadge :service="service" size="sm" :show-cutover="false" />
    </span>

    <div class="svc-row__facts" :class="{ 'svc-row__facts--open': factsOpen }">
      <button
        type="button"
        class="svc-row__more"
        :aria-expanded="factsOpen"
        :aria-controls="`service-facts-${service.id}`"
        :aria-label="factsLabel"
        data-testid="service-row-more"
        @click="factsOpen = !factsOpen"
      >
        <span v-if="factsOpen">{{ t('serviceCenter.healthStrip.showLess') }}</span>
        <span v-else-if="trafficStatsEnabled && traffic" :title="trafficTitle">{{ formatBytes(traffic.usedBytes) }}</span>
        <span v-else>{{ t('serviceCenter.guide.facts') }}</span>
        <span :class="factsOpen ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>
      <div :id="`service-facts-${service.id}`" class="svc-row__details">
        <!-- Backend -->
        <span
          class="svc-row__cell svc-row__backend"
          :title="`${t('serviceCenter.fields.backends')}: ${backendsSummary}`"
          data-testid="service-row-backend"
        >
          <span class="svc-row__cell-label">{{ t('serviceCenter.fields.backends') }}</span>
          <span class="svc-row__mono">{{ backendsSummary }}</span>
        </span>

        <!-- Entry node + path badge -->
        <span class="svc-row__cell svc-row__node" :class="{ 'svc-row__node--na': !showRouteInfo }" data-testid="service-row-route">
          <span class="svc-row__cell-label">{{ t('serviceCenter.fields.entryNode') }}</span>
          <button
            v-if="showRouteInfo && service.entry_agent_id"
            type="button"
            class="svc-row__node-name svc-row__node-btn"
            :title="[nodesTitle, pathBadge.label].join(' · ')"
            data-testid="service-row-node-filter"
            @click="$emit('select-node', service.entry_agent_id)"
          >{{ nodesText }}</button>
          <span v-else-if="showRouteInfo" class="svc-row__node-name" :title="nodesText">{{ nodesText }}</span>
          <span
            v-if="showRouteInfo"
            class="svc-row__path"
            :data-mode="pathBadge.mode"
            :class="`svc-row__path--${pathBadge.tone}`"
            data-testid="service-row-path"
          >{{ pathBadge.label }}</span>
          <span v-if="!showRouteInfo" class="svc-row__muted">—</span>
        </span>

        <!-- Cycle traffic -->
        <span v-if="trafficStatsEnabled" class="svc-row__cell svc-row__traffic" data-testid="service-row-traffic">
          <span class="svc-row__cell-label">{{ t('serviceCenter.fields.cycleTraffic') }}</span>
          <button
            v-if="traffic"
            type="button"
            class="svc-row__traffic-btn"
            :title="trafficTitle"
            @click="$emit('open-traffic', service)"
          >{{ formatBytes(traffic.usedBytes) }}</button>
          <span v-else class="svc-row__muted">{{ t('serviceCenter.traffic.noData') }}</span>
        </span>

        <!-- Certificate expiry -->
        <span class="svc-row__cell svc-row__cert-cell" :class="{ 'svc-row__cert-cell--na': !certDisplay.applicable }">
          <span class="svc-row__cell-label">{{ t('serviceCenter.fields.certificate') }}</span>
          <span
            v-if="certDisplay.applicable"
            class="svc-row__cert"
            :class="`svc-row__cert--${certDisplay.tone}`"
            :title="certDisplay.title"
            data-testid="service-row-cert"
          >
            <span :class="certDisplay.tone === 'danger' ? 'i-ph-lock-simple-open' : 'i-ph-lock-simple'" aria-hidden="true"></span>
            {{ certDisplay.text }}
          </span>
          <span v-else class="svc-row__muted">—</span>
        </span>
      </div>
    </div>

    <!-- Quick edit + Switch + menu -->
    <span class="svc-row__actions" data-testid="resource-row-actions">
      <button
        v-if="service.status !== 'deleting'"
        type="button"
        class="svc-row__quick-edit"
        :aria-label="`${t('serviceCenter.actions.quickEdit')}: ${displayName}`"
        :title="t('serviceCenter.actions.quickEdit')"
        data-testid="service-row-quick-edit"
        @click="$emit('edit', service)"
      >
        <span class="i-ph-pencil-simple" aria-hidden="true"></span>
      </button>
      <span class="svc-row__toggle-slot">
        <BaseSwitch
          v-if="service.status !== 'deleting'"
          :model-value="service.enabled === true"
          size="sm"
          :disabled="toggling"
          :aria-label="t('serviceCenter.actions.toggleEnabled', { name: displayName })"
          data-testid="service-row-toggle"
          @update:model-value="$emit('toggle-enabled', service, $event)"
        />
      </span>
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
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseMenu, BaseSwitch } from '../../base'
import { formatBytes } from '../../../utils/trafficStats.js'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import ServiceEntryAddress from './ServiceEntryAddress.vue'
import ServiceTagList from './ServiceTagList.vue'
import { serviceListItemEvents, serviceListItemProps, useServiceListItem } from './useServiceListItem.js'

const props = defineProps(serviceListItemProps)
const emit = defineEmits(serviceListItemEvents)
const {
  t, detailRoute, displayName, kindLabel, pathBadge, backendsSummary, certDisplay, attention,
  traffic, showRouteInfo, nodesText, nodesTitle, upgradeNodeLink, trafficTitle, attentionRoute,
  menuItems, handleMenuSelect
} = useServiceListItem(props, emit)

const factsOpen = ref(false)
const factsLabel = computed(() => {
  const label = t('serviceCenter.guide.toggleFacts', { name: displayName.value })
  return props.trafficStatsEnabled && traffic.value
    ? [label, t('serviceCenter.fields.cycleTraffic'), formatBytes(traffic.value.usedBytes)].join(' · ')
    : label
})

function handleAttentionAction() {
  const key = attention.value?.action?.key
  if (key === 'retry') emit('retry', props.service)
  else if (key === 'diagnose') emit('diagnose', props.service)
}

</script>

<style scoped>
/* The column template is shared with the list header, including the optional
   traffic and multi-select columns. Rows remain ordinary links and buttons. */
.svc-row {
  display: grid;
  grid-template-columns: var(--svc-cols);
  align-items: center;
  column-gap: var(--svc-gap);
  box-sizing: border-box;
  min-height: 3rem;
  min-width: 0;
  padding: var(--space-1) var(--svc-padding);
  border-bottom: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
  line-height: 1.125rem;
  color: var(--color-text-secondary);
  font-variant-numeric: tabular-nums;
  transition: background var(--duration-fast) var(--ease-default);
}

.svc-row--selectable { grid-template-columns: var(--svc-selection) var(--svc-cols); }
.svc-row:last-child { border-bottom: 0; }
.svc-row:hover,
.svc-row:focus-within { background: var(--color-bg-subtle); }
.svc-row.svc-row--selected { background: var(--color-primary-subtle); }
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
.svc-row__cell,
.svc-row__title-line,
.svc-row__identity {
  min-width: 0;
}

.svc-row__title-line,
.svc-row__identity,
.svc-row__status,
.svc-row__cell {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
}

.svc-row__title-line:has(.resource-tags--expanded) { flex-wrap: wrap; }
.svc-row__title-line :deep(.resource-tags--expanded) { flex-basis: 100%; }
.svc-row__identity { flex-shrink: 1; }
.svc-row__title-line :deep(.resource-tags) {
  flex-shrink: 2;
  opacity: 0.8;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.svc-row:hover .svc-row__title-line :deep(.resource-tags),
.svc-row:focus-within .svc-row__title-line :deep(.resource-tags) {
  opacity: 1;
}

.svc-row__kind {
  flex-shrink: 0;
  font-size: 0.875rem;
  color: var(--color-text-muted);
}

.svc-row__name,
.svc-row__node-name,
.svc-row__notice-text,
.svc-row__mono {
  min-width: 0;
  text-overflow: ellipsis;
  overflow: hidden;
  white-space: nowrap;
}

.svc-row__name {
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  text-decoration: none;
  border-radius: var(--radius-xs);
}

.svc-row__name:hover,
.svc-row__node-btn:hover,
.svc-row__traffic-btn:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-row__status :deep(.status-pill) {
  height: auto;
  min-height: 1.25rem;
  max-width: 100%;
  white-space: normal;
  line-height: 1rem;
  padding: 0;
  background: transparent;
}

.svc-row__status :deep(.status-pill__dot) { width: 7px; height: 7px; }
.svc-row__status :deep(.status-pill__dot::after) { display: none; }

.svc-row__notice {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  font-size: var(--text-xs);
  min-width: 0;
  line-height: 1.0625rem;
}

.svc-row__notice--danger { color: var(--color-danger-text); }
.svc-row__notice--warning { color: var(--color-warning-text); }
.svc-row__notice--info { color: var(--color-text-tertiary); }

.svc-row__notice-action,
.svc-row__node-btn,
.svc-row__traffic-btn,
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

.svc-row__notice-action {
  flex-shrink: 0;
  font-weight: var(--font-medium);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.svc-row__notice-action:hover { text-decoration-thickness: 2px; }
.svc-row__notice-action:disabled { opacity: 0.6; cursor: wait; }
.svc-row__notice--info .svc-row__notice-action { color: var(--color-primary); }

.svc-row__facts,
.svc-row__details { display: contents; }

.svc-row__more,
.svc-row__cell-label { display: none; }

.svc-row__mono {
  font-variant-numeric: tabular-nums;
  user-select: all;
}

.svc-row__node {
  gap: var(--space-2);
  flex-wrap: wrap;
  row-gap: 1px;
}

.svc-row__node-name {
  max-width: 100%;
  display: block;
}

.svc-row__path {
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  white-space: nowrap;
  font-weight: var(--font-normal);
}

.svc-row__path--primary { color: var(--color-text-tertiary); }
.svc-row__path--warning { color: var(--color-warning-text); }
.svc-row__traffic { justify-content: flex-end; }

@container svc-list (width > 42rem) {
  .svc-row__path[data-mode="direct"] { display: none; }
}
.svc-row__traffic-btn {
  color: var(--color-text-primary);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.svc-row__muted { color: var(--color-text-muted); }

.svc-row__cert {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  font-size: var(--text-xs);
  line-height: 1.0625rem;
}

.svc-row__cert > span { flex-shrink: 0; }
.svc-row__cert--success > span { display: none; }
.svc-row__cert--danger { color: var(--color-danger-text); }
.svc-row__cert--warning { color: var(--color-warning-text); }
.svc-row__cert--primary { color: var(--color-primary); }

.svc-row__actions {
  display: flex;
  align-items: center;
  justify-self: end;
  gap: var(--space-1);
}

.svc-row__quick-edit,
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

.svc-row__quick-edit:hover,
.svc-row__actions :deep(.base-menu__trigger:hover),
.svc-row__actions :deep(.base-menu__trigger--open) {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.svc-row__toggle-slot { display: inline-flex; align-items: center; }

/* Tablet: keep consistent columns by stacking node under backend, and
   certificate under traffic. Long names never move adjacent columns. */
@container svc-list (42rem < width < 62rem) {
  .svc-row { grid-template-rows: 1fr 1fr; }
  .svc-row__select { grid-column: check; grid-row: 1 / 3; }
  .svc-row__main { grid-column: service; grid-row: 1 / 3; }
  .svc-row__status { grid-column: state; grid-row: 1 / 3; }
  .svc-row__actions { grid-column: actions; grid-row: 1 / 3; }
  .svc-row__backend { grid-column: route; grid-row: 1; align-self: end; }
  .svc-row__node { grid-column: route; grid-row: 2; align-self: start; flex-wrap: nowrap; }
  .svc-row__node--na { display: none; }
  .svc-row__traffic { grid-column: usage; grid-row: 1; align-self: end; }
  .svc-row__cert-cell { grid-column: usage; grid-row: 2; align-self: start; justify-content: flex-end; }
  .svc-row__cert-cell--na { display: none; }
  .svc-row:not(:has(.svc-row__traffic)) .svc-row__cert-cell,
  .svc-row:has(.svc-row__node--na) .svc-row__backend,
  .svc-row:has(.svc-row__cert-cell--na) .svc-row__traffic {
    grid-row: 1 / 3;
    align-self: center;
  }
  .svc-row__node-name { color: var(--color-text-tertiary); }
}

/* On phones the headline carries service state, and the next line pairs the
   access address with cycle use. The disclosure reveals the full route. */
@container svc-list (max-width: 42rem) {
  .svc-row {
    --svc-mobile: [start] minmax(0, 1fr) [state] auto [actions] auto;
    grid-template-columns: var(--svc-mobile);
    column-gap: var(--space-2);
    padding: var(--space-2) var(--space-3-5);
    font-size: var(--text-sm);
  }
  .svc-row--selectable { grid-template-columns: var(--svc-selection) var(--svc-mobile); }
  .svc-row__main, .svc-row__title-line { display: contents; }
  .svc-row__select { grid-column: check; grid-row: 1; }
  .svc-row__identity { grid-column: start; grid-row: 1; gap: var(--space-1); }
  .svc-row__status { grid-column: state; grid-row: 1; max-width: 6rem; }
  .svc-row__actions { grid-column: actions; grid-row: 1; gap: var(--space-2-5); }
  .svc-row__actions :deep(.base-menu__trigger) { width: 2.25rem; min-height: 2.25rem; }
  .svc-row__quick-edit { display: none; }
  .svc-row__name {
    font-size: var(--text-base);
    line-height: 1.25rem;
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .svc-row :deep(.entry-address) { grid-column: start / actions; grid-row: 2; }
  .svc-row__more {
    grid-column: actions;
    grid-row: 2;
    display: inline-flex;
    align-items: center;
    justify-self: end;
    gap: var(--space-1);
    min-height: 2.25rem;
    color: var(--color-text-secondary);
    font-size: var(--text-xs);
    font-weight: var(--font-medium);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .svc-row__more:is(:hover, :focus-visible, [aria-expanded="true"]) { color: var(--color-primary); }
  .svc-row__more > span:last-child { font-size: 0.9375rem; }
  .svc-row:has(.svc-row__facts--open) :deep(.entry-address__text) {
    overflow-wrap: anywhere;
    white-space: normal;
  }
  .svc-row__notice {
    grid-column: start / -1;
    grid-row: 3;
    min-height: 1.5rem;
    justify-content: space-between;
    gap: var(--space-2);
  }
  .svc-row__notice-text { white-space: normal; overflow-wrap: anywhere; }
  .svc-row__notice-action { display: inline-flex; align-items: center; min-height: 2rem; }

  .svc-row__title-line :deep(.resource-tags) { display: none; }
  .svc-row:has(.svc-row__facts--open) .svc-row__title-line :deep(.resource-tags) {
    grid-column: start / -1;
    grid-row: 4;
    display: flex;
    flex-wrap: wrap;
  }

  .svc-row__details { display: none; }
  .svc-row__facts--open .svc-row__details {
    display: grid;
    grid-column: start / -1;
    grid-row: 5;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-1);
    padding-block: var(--space-2) var(--space-1);
    margin-top: var(--space-1);
    border-top: 1px solid var(--color-border-subtle);
  }
  .svc-row__cell {
    min-height: 1.75rem;
    align-items: center;
    justify-content: flex-start;
    flex-wrap: nowrap;
    line-height: 1.25rem;
    font-size: var(--text-xs);
  }
  .svc-row__cell-label {
    display: block;
    width: 30%;
    flex-shrink: 0;
    color: var(--color-text-tertiary);
  }
  .svc-row__node-name, .svc-row__mono { white-space: normal; overflow-wrap: anywhere; }
  .svc-row__node-btn, .svc-row__traffic-btn { color: var(--color-primary); }
  .svc-row__cert-cell--na, .svc-row__node--na { display: none; }
}

@container svc-list (max-width: 24rem) {
  .svc-row__kind { display: none; }
}

@container svc-list (max-width: 22rem) {
  .svc-row { column-gap: var(--space-1); padding-inline: var(--space-2-5); }
  .svc-row__name { font-size: var(--text-sm); }
  .svc-row__actions { gap: var(--space-2); }
  .svc-row__status { max-width: 5rem; }
  .svc-row__details .svc-row__cell { flex-wrap: wrap; }
  .svc-row__cell-label { width: 100%; }
}

@media (hover: hover) and (pointer: fine) {
  .svc-row:not(:hover, :focus-within) .svc-row__quick-edit,
  .svc-row:not(:hover, :focus-within) :deep(.entry-address__link .i-ph-arrow-square-out) {
    opacity: 0;
  }
}
</style>
