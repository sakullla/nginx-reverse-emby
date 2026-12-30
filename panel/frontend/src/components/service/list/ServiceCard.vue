<template>
  <article
    class="svc-card"
    :class="{
      'svc-card--selected': selected,
      'svc-card--inspected': inspected,
      'svc-card--disabled': service.enabled === false,
      'svc-card--deleting': service.status === 'deleting'
    }"
    :data-proto="protocol.proto"
    @mousedown.shift="onRangeMouseDown"
    @click="onItemClick"
    :data-testid="`service-card-${service.id}`"
  >
    <div class="svc-card__head">
      <div class="svc-card__title-group">
        <label v-if="selectable" class="svc-card__check" @click.stop>
          <input
            type="checkbox"
            class="svc-card__checkbox"
            :checked="selected"
            :aria-label="t('ui.table.selectRow', { name: displayName })"
            data-testid="service-card-checkbox"
            @click="rememberSelectionModifier"
            @change="toggleCheckbox"
          />
        </label>
        <RouterLink
          class="svc-card__name"
          :to="detailRoute"
          :title="displayName"
          data-testid="service-card-link"
        >
          {{ displayName }}
        </RouterLink>
      </div>

      <div class="svc-card__head-actions">
        <button
          type="button"
          class="svc-card__inspect"
          :class="{ 'svc-card__inspect--active': inspected }"
          :aria-pressed="inspected ? 'true' : 'false'"
          :title="t('serviceCenter.actions.quickInspect')"
          :aria-label="t('serviceCenter.actions.quickInspectFor', { name: displayName })"
          data-testid="service-card-inspect"
          @click.stop="$emit('inspect', service)"
        >
          <span class="i-ph-sidebar-simple" aria-hidden="true"></span>
        </button>
        <span class="svc-card__toggle-slot">
          <BaseSwitch
            v-if="service.status !== 'deleting'"
            :model-value="service.enabled === true"
            size="sm"
            :disabled="toggling"
            :aria-label="t('serviceCenter.actions.toggleEnabled', { name: displayName })"
            data-testid="service-card-toggle"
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
      </div>
    </div>

    <div class="svc-card__status-row">
      <ServiceStatusBadge :service="service" size="sm" :show-cutover="false" class="svc-card__status" />
      <ServiceTagList :service="service" card @select="$emit('select-tag', $event)" />
      <span v-if="pathBadge.relay && singleNode" class="svc-card__relay" data-testid="service-card-path">
        <span class="i-ph-arrows-left-right" aria-hidden="true"></span>
        {{ pathBadge.label }}
      </span>
    </div>
    <ServiceEntryAddress :service="service" :agents="entryAgents" card />

    <dl class="svc-card__facts">
      <div v-if="showRouteInfo && !singleNode">
        <dt>
          <span class="i-ph-path" aria-hidden="true"></span>
          {{ t('serviceCenter.fields.path') }}
        </dt>
        <dd class="svc-card__nodes" data-testid="service-card-route">
          <ServiceRouteNodes
            :service="service"
            :agents="entryAgents"
            :hops="routeHops"
            card
            @select-node="$emit('select-node', $event)"
            @select-via="$emit('select-via', $event)"
          />
          <span v-if="pathBadge.relay" class="svc-card__relay" data-testid="service-card-path">{{ pathBadge.label }}</span>
        </dd>
      </div>
      <div>
        <dt>
          <span class="i-ph-hard-drives" aria-hidden="true"></span>
          {{ t('serviceCenter.fields.backends') }}
        </dt>
        <dd :title="backendTitle" data-testid="service-card-backend">
          <template v-for="(segment, index) in backendSegments" :key="index">
            <span v-if="index > 0" aria-hidden="true"> · </span>
            <span
              :class="segment.tone !== 'neutral' ? `svc-card__backend--${segment.tone}` : undefined"
              :data-tone="segment.tone !== 'neutral' ? segment.tone : undefined"
            >
              <template v-for="(part, idx) in breakableUrl(segment.text)" :key="idx"><wbr v-if="idx" />{{ part }}</template>
            </span>
          </template>
        </dd>
      </div>
      <div v-if="trafficStatsEnabled" data-testid="service-card-traffic">
        <dt>
          <span class="i-ph-chart-bar" aria-hidden="true"></span>
          {{ t('serviceCenter.fields.cycleTraffic') }}
        </dt>
        <dd>
          <ServiceTrafficValue
            :traffic="traffic"
            :peak="trafficPeak"
            :title="trafficTitle"
            :name="displayName"
            missing-test-id="service-card-traffic-nodata"
            @open="$emit('open-traffic', service)"
          />
        </dd>
      </div>
    </dl>

    <ServiceNotices class="svc-card__notices" :notices="notices" :retrying="retrying" test-prefix="service-card" @action="$emit($event, service)" />
  </article>
</template>

<script setup>
import { breakableUrl } from '../../../utils/breakableUrl.js'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseMenu, BaseSwitch } from '../../base'
import ServiceRouteNodes from './ServiceRouteNodes.vue'
import ServiceTagList from './ServiceTagList.vue'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import ServiceEntryAddress from './ServiceEntryAddress.vue'
import ServiceTrafficValue from './ServiceTrafficValue.vue'
import ServiceNotices from './ServiceNotices.vue'
import { serviceProtocolBadge } from './servicePresenter.js'
import { serviceListItemEvents, serviceListItemProps, useServiceListItem } from './useServiceListItem.js'

const props = defineProps({
  ...serviceListItemProps,
  inspected: { type: Boolean, default: false }
})
const emit = defineEmits(serviceListItemEvents)
const {
  t, detailRoute, displayName, pathBadge, showRouteInfo, routeHops, backendSegments, backendTitle, notices, traffic, trafficTitle,
  menuItems, handleMenuSelect, onItemClick, onRangeMouseDown, rememberSelectionModifier, toggleCheckbox
} = useServiceListItem(props, emit)
const protocol = computed(() => serviceProtocolBadge(props.service, t))
</script>

<style scoped>
.svc-card {
  position: relative;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-3-5) var(--space-4);
  border: 1px solid var(--color-border-default);
  border-radius: var(--radius-xl);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
  font-size: var(--text-sm);
  line-height: 1.45;
  font-variant-numeric: tabular-nums;
}

.svc-card:hover,
.svc-card:focus-within {
  border-color: var(--color-border-strong);
  box-shadow: var(--shadow-surface-hover);
}

.svc-card--selected,
.svc-card--selected:hover,
.svc-card--selected:focus-within,
.svc-card--inspected,
.svc-card--inspected:hover,
.svc-card--inspected:focus-within {
  border-color: var(--color-primary);
  box-shadow: 0 0 0 1px var(--color-primary), var(--shadow-surface-hover);
  background: color-mix(in srgb, var(--color-primary) 3%, var(--color-bg-surface));
}

.svc-card__head,
.svc-card__title-group,
.svc-card__head-actions {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: var(--space-2);
}

.svc-card__head { justify-content: space-between; }

.svc-card__check {
  display: grid;
  align-items: center;
  min-height: 2.125rem;
  cursor: pointer;
}

.svc-card__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
  cursor: pointer;
}

.svc-card__name {
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
  font-size: var(--text-md);
  font-weight: var(--font-semibold);
  text-decoration: none;
}
.svc-card--disabled .svc-card__name,
.svc-card--deleting .svc-card__name { color: var(--color-text-muted); }

.svc-card__head-actions {
  flex-shrink: 0;
  gap: var(--space-1);
  margin-right: calc(-1 * var(--space-1-5));
}

.svc-card__toggle-slot { display: flex; }
.svc-card__inspect {
  width: 2rem;
  height: 2rem;
  min-height: 2rem;
  border-radius: var(--radius-md);
  border: 1px solid transparent;
  background: transparent;
  display: inline-grid;
  place-items: center;
  padding: 0;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  cursor: pointer;
  transition:
    color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default);
}
.svc-card__inspect:hover,
.svc-card__inspect:focus-visible,
.svc-card__inspect--active {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
  border-color: var(--color-primary-200);
}
.svc-card__inspect:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
.svc-card__head-actions :deep(.base-menu__trigger) {
  width: 2rem;
  height: 2rem;
  min-height: 2rem;
  border-radius: var(--radius-md);
  border: 0;
  background: transparent;
  display: inline-grid;
  place-items: center;
  padding: 0;
  color: var(--color-text-tertiary);
  font-size: 1rem;
  cursor: pointer;
}
.svc-card__head-actions :deep(.base-menu__trigger:hover),
.svc-card__head-actions :deep(.base-menu__trigger--open) {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.svc-card__status-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
}

.svc-card__status-row :deep(.resource-tags) { margin-inline-start: auto; }
.svc-card__status-row :deep(.resource-tags button) {
  border-radius: var(--radius-md);
  font-size: 0.6875rem;
  line-height: 1.25rem;
}
.svc-card__status-row :deep(.resource-tags button:not(:hover, :focus-visible)) {
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
}

.svc-card__relay {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  height: 1.1875rem;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-xs);
  border: 1px solid var(--color-proto-relay-border);
  background: var(--color-proto-relay-bg);
  color: var(--color-proto-relay-text);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  white-space: nowrap;
}

.svc-card__facts {
  container: service-card / inline-size;
  display: grid;
  gap: var(--space-1-5);
  margin: 0;
  padding-top: var(--space-0-5);
  font-size: var(--text-xs);
}

.svc-card__facts > div {
  display: grid;
  align-items: center;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: var(--space-3);
  line-height: 1.35rem;
}

.svc-card__facts dt {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  color: var(--color-text-tertiary);
  white-space: nowrap;
}
.svc-card__facts dt > span { font-size: var(--text-base); }
.svc-card__facts dd {
  margin: 0;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  text-align: right;
}
.svc-card__nodes {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: var(--space-1-5);
}
.svc-card__backend--danger {
  display: inline-flex;
  align-items: center;
  padding: 0 0.3125rem;
  border-radius: var(--radius-xs);
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
  font-family: var(--font-sans);
  font-weight: var(--font-semibold);
}
.svc-card__backend--warning {
  display: inline-flex;
  align-items: center;
  padding: 0 0.3125rem;
  border-radius: var(--radius-xs);
  background: var(--color-warning-soft);
  color: var(--color-warning-text);
  font-family: var(--font-sans);
  font-weight: var(--font-semibold);
}
.svc-card__name:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-card__notices {
  margin-top: auto;
  display: grid;
  gap: var(--space-1);
}
.svc-card__notices :deep(.svc-notice) {
  justify-content: space-between;
  min-height: 2rem;
  padding: var(--space-1) var(--space-2-5);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}
.svc-card__notices :deep(.svc-notice--danger) { background: var(--color-danger-soft); }
.svc-card__notices :deep(.svc-notice--warning) { background: var(--color-warning-soft); }
.svc-card__notices :deep(.svc-notice__text) { -webkit-line-clamp: unset; }

@container service-card (width < 18rem) {
  .svc-card__facts dt > span { display: none; }
  .svc-card__facts > div { gap: var(--space-1-5); }
}

@media (pointer: coarse) {
  .svc-card__head-actions :deep(.base-menu__trigger) {
    min-height: 2.25rem;
    width: 2.25rem;
  }
  .svc-card__head-actions { gap: var(--space-1-5); }
}

@media (max-width: 375px) {
  .svc-card { padding-inline: var(--space-3); }
  .svc-card__title-group { gap: var(--space-1); }
  .svc-card__head-actions { gap: var(--space-1); }
}
</style>
