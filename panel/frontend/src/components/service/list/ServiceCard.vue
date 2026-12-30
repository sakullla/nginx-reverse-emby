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
            @change="$emit('toggle-select', service.id)"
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
      <span v-if="pathBadge.relay" class="svc-card__relay" data-testid="service-card-path">
        <span class="i-ph-arrows-left-right" aria-hidden="true"></span>
        {{ pathBadge.label }}
      </span>
    </div>
    <ServiceEntryAddress :service="service" :agents="entryAgents" card />

    <dl class="svc-card__facts">
      <div>
        <dt>{{ t('serviceCenter.fields.backends') }}</dt>
        <dd :title="backendTitle" data-testid="service-card-backend">
          <template v-for="(segment, index) in backendSegments" :key="index">
            <span v-if="index > 0" aria-hidden="true"> · </span>
            <span
              :class="segment.tone !== 'neutral' ? `svc-card__backend--${segment.tone}` : undefined"
              :data-tone="segment.tone !== 'neutral' ? segment.tone : undefined"
            >{{ segment.text }}</span>
          </template>
        </dd>
      </div>
      <div v-if="trafficStatsEnabled" data-testid="service-card-traffic">
        <dt>{{ t('serviceCenter.fields.cycleTraffic') }}</dt>
        <dd>
          <button
            v-if="traffic"
            type="button"
            class="svc-card__value"
            :title="trafficTitle"
            @click="$emit('open-traffic', service)"
          >{{ formatBytes(traffic.usedBytes) }}</button>
          <span v-else class="visually-hidden" data-testid="service-card-traffic-nodata">{{ t('serviceCenter.traffic.noData') }}</span>
        </dd>
      </div>
    </dl>

    <ServiceNotices class="svc-card__notices" :notices="notices" :retrying="retrying" test-prefix="service-card" @action="$emit($event, service)" />
  </article>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseMenu, BaseSwitch } from '../../base'
import { formatBytes } from '../../../utils/trafficStats.js'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import ServiceEntryAddress from './ServiceEntryAddress.vue'
import ServiceNotices from './ServiceNotices.vue'
import { serviceProtocolBadge } from './servicePresenter.js'
import { serviceListItemEvents, serviceListItemProps, useServiceListItem } from './useServiceListItem.js'

const props = defineProps({
  ...serviceListItemProps,
  inspected: { type: Boolean, default: false }
})
const emit = defineEmits(serviceListItemEvents)
const {
  t, detailRoute, displayName, pathBadge, backendSegments, backendTitle, notices, traffic, trafficTitle,
  menuItems, handleMenuSelect
} = useServiceListItem(props, emit)
const protocol = computed(() => serviceProtocolBadge(props.service, t))
</script>

<style scoped>
.svc-card {
  position: relative;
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
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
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

.svc-card__status {
  align-self: flex-start;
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
  display: grid;
  gap: var(--space-1-5);
  margin: 0;
  padding-top: var(--space-2-5);
  border-top: 1px solid var(--color-border-subtle);
  font-size: var(--text-xs);
}

.svc-card__facts > div {
  display: grid;
  align-items: baseline;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: var(--space-3);
  line-height: 1.35rem;
}

.svc-card__facts dt {
  color: var(--color-text-tertiary);
  white-space: nowrap;
}
.svc-card__facts dd {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  text-align: right;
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
.svc-card__value {
  color: var(--color-text-primary);
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  padding: 0;
  font: inherit;
  font-family: var(--font-mono);
  font-weight: var(--font-semibold);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
  min-height: 1.5rem;
  cursor: pointer;
}
.svc-card__name:hover, .svc-card__value:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.svc-card__notices { margin-top: auto; }
.svc-card__notices :deep(.svc-notice) { justify-content: space-between; min-height: 1.5rem; }
.svc-card__notices :deep(.svc-notice__text) { white-space: normal; overflow-wrap: anywhere; }

/* Keep copy and open subtly visible on cards, rising to full clarity on hover/focus. */
.svc-card:not(:hover, :focus-within) :deep(:is(.entry-address__copy, .entry-address__link .i-ph-arrow-square-out)) {
  opacity: 0.65;
  transition: opacity var(--duration-fast) var(--ease-default);
}

@media (hover: hover) and (pointer: fine) {
  .svc-card :deep(.entry-address__text) { white-space: nowrap; }
}

@media (pointer: coarse) {
  .svc-card__value { min-height: 2rem; }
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
