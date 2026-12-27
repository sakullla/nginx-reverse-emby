<template>
  <article
    class="svc-card"
    :class="{
      'svc-card--selected': selected,
      'svc-card--disabled': service.enabled === false,
      'svc-card--deleting': service.status === 'deleting'
    }"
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
        <span
          class="svc-card__kind"
          :class="service.kind === 'web' ? 'i-ph-globe-simple' : 'i-ph-plugs-connected'"
          :title="kindLabel"
          role="img"
          :aria-label="kindLabel"
          data-testid="service-kind-badge"
        ></span>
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
          v-if="service.status !== 'deleting'"
          type="button"
          class="svc-card__quick-edit"
          :aria-label="`${t('serviceCenter.actions.quickEdit')}: ${displayName}`"
          :title="t('serviceCenter.actions.quickEdit')"
          data-testid="service-card-quick-edit"
          @click="$emit('edit', service)"
        >
          <span class="i-ph-pencil-simple" aria-hidden="true"></span>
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
      <ServiceStatusBadge :service="service" size="sm" />
      <span
        v-if="certDisplay.applicable"
        class="svc-card__cert"
        :class="`svc-card__cert--${certDisplay.tone}`"
        :title="certDisplay.title"
        data-testid="service-card-cert"
      >
        <span :class="certDisplay.tone === 'danger' ? 'i-ph-lock-simple-open' : 'i-ph-lock-simple'" aria-hidden="true"></span>
        {{ certDisplay.text }}
      </span>
    </div>

    <ServiceEntryAddress :service="service" :agents="entryAgents" card />

    <dl class="svc-card__facts">
      <div>
        <dt>{{ t('serviceCenter.fields.backends') }}</dt>
        <dd data-testid="service-card-backend">{{ backendsSummary }}</dd>
      </div>
      <div v-if="showRouteInfo">
        <dt>{{ t('serviceCenter.fields.entryNode') }}</dt>
        <dd>
          <button
            v-if="service.entry_agent_id"
            type="button"
            class="svc-card__value"
            :title="nodesTitle"
            data-testid="service-card-nodes"
            @click="$emit('select-node', service.entry_agent_id)"
          >{{ nodesText }}</button>
          <span v-else data-testid="service-card-nodes">{{ nodesText }}</span>
          <span class="svc-card__path" :class="`svc-card__path--${pathBadge.tone}`">{{ pathBadge.label }}</span>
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
          <span v-else data-testid="service-card-traffic-nodata">{{ t('serviceCenter.traffic.noData') }}</span>
        </dd>
      </div>
    </dl>

    <ServiceTagList :service="service" card @select="$emit('select-tag', $event)" />

    <div
      v-if="attention"
      class="svc-card__notice"
      :class="`svc-card__notice--${attention.tone}`"
      data-testid="service-card-notice"
    >
      <span class="svc-card__notice-text">{{ attention.reason }}</span>
      <RouterLink
        v-if="attention.action?.key === 'upgrade'"
        class="svc-card__notice-link"
        :to="upgradeNodeLink"
        data-testid="service-card-upgrade-link"
      >
        {{ attention.action.label }}
      </RouterLink>
      <RouterLink
        v-else-if="attention.action?.key === 'detail'"
        class="svc-card__notice-link"
        :to="attentionRoute"
        data-testid="service-card-cutover-link"
      >
        {{ attention.action.label }}
      </RouterLink>
      <BaseButton
        v-else-if="attention.action?.key === 'retry'"
        variant="ghost"
        size="sm"
        :disabled="retrying"
        data-testid="service-card-retry"
        @click="$emit('retry', service)"
      >
        {{ retrying ? t('serviceCenter.list.retrying') : attention.action.label }}
      </BaseButton>
      <BaseButton
        v-else-if="attention.action?.key === 'diagnose'"
        variant="ghost"
        size="sm"
        data-testid="service-card-diagnose"
        @click="$emit('diagnose', service)"
      >
        {{ attention.action.label }}
      </BaseButton>
    </div>

  </article>
</template>

<script setup>
import { RouterLink } from 'vue-router'
import { BaseButton, BaseMenu, BaseSwitch } from '../../base'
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
</script>

<style scoped>
.svc-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  min-width: 0;
  padding: var(--space-4);
  border: 0;
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  transition: box-shadow var(--duration-fast) var(--ease-default), background-color var(--duration-fast) var(--ease-default);
  font-size: var(--text-sm);
  line-height: 1.45;
  font-variant-numeric: tabular-nums;
}

.svc-card:hover,
.svc-card:focus-within {
  box-shadow: var(--shadow-surface-hover);
}

.svc-card--selected,
.svc-card--selected:hover,
.svc-card--selected:focus-within {
  box-shadow: 0 0 0 1.5px var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 4%, var(--color-bg-surface));
}

.svc-card__head,
.svc-card__title-group,
.svc-card__head-actions,
.svc-card__status-row,
.svc-card__cert,
.svc-card__notice {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: var(--space-2);
}

.svc-card__head,
.svc-card__status-row { justify-content: space-between; }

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

.svc-card__kind {
  font-size: 1rem;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.svc-card__name {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  text-decoration: none;
  overflow-wrap: anywhere;
}
.svc-card--disabled .svc-card__name,
.svc-card--deleting .svc-card__name { color: var(--color-text-muted); }

.svc-card__head-actions {
  flex-shrink: 0;
  gap: var(--space-1);
  margin-right: calc(-1 * var(--space-1-5));
}

.svc-card__toggle-slot { display: flex; }
.svc-card__quick-edit,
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
.svc-card__quick-edit:hover,
.svc-card__head-actions :deep(.base-menu__trigger:hover),
.svc-card__head-actions :deep(.base-menu__trigger--open) {
  color: var(--color-primary);
  background: var(--color-primary-subtle);
}

.svc-card__status-row { flex-wrap: wrap; }
.svc-card__cert {
  gap: var(--space-1);
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}
.svc-card__cert--success > span { color: var(--color-success-text); }
.svc-card__cert--danger { color: var(--color-danger-text); }
.svc-card__cert--warning { color: var(--color-warning-text); }
.svc-card__cert--primary { color: var(--color-primary); }

.svc-card__facts {
  display: grid;
  gap: var(--space-1);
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

.svc-card__facts dt { color: var(--color-text-tertiary); }
.svc-card__facts dd {
  margin: 0;
  color: var(--color-text-primary);
  text-align: right;
  overflow-wrap: anywhere;
}
.svc-card__value {
  color: inherit;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  padding: 0;
  font: inherit;
  text-align: right;
  overflow-wrap: anywhere;
  min-height: 1.5rem;
  cursor: pointer;
}
.svc-card__name:hover, .svc-card__value:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 3px;
}
.svc-card__path { margin-left: var(--space-1-5); color: var(--color-text-muted); }
.svc-card__path--primary { color: var(--color-text-tertiary); }
.svc-card__path--warning { color: var(--color-warning-text); }

.svc-card__notice {
  flex-wrap: wrap;
  justify-content: space-between;
  font-size: var(--text-xs);
  line-height: 1.25rem;
  font-weight: var(--font-medium);
  min-height: 2rem;
  margin-top: auto;
}
.svc-card__notice--info { color: var(--color-info-text); }
.svc-card__notice--warning { color: var(--color-warning-text); }
.svc-card__notice--danger { color: var(--color-danger-text); }
.svc-card__notice-text { flex: 1 1 7rem; overflow-wrap: anywhere; }
.svc-card__notice-link,
.svc-card__notice .btn {
  min-height: 1.875rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0 var(--space-1);
  color: inherit;
  font-size: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-underline-offset: 3px;
}

@media (pointer: coarse) {
  .svc-card__value { min-height: 2rem; }
  .svc-card__quick-edit, .svc-card__head-actions :deep(.base-menu__trigger) {
    min-height: 2.25rem;
    width: 2.25rem;
  }
  .svc-card__head-actions { gap: var(--space-1-5); }
  .svc-card__notice-link, .svc-card__notice .btn { min-height: 2.125rem; }
}

@media (max-width: 375px) {
  .svc-card { padding-inline: var(--space-3); }
  .svc-card__title-group { gap: var(--space-1); }
  .svc-card__kind { display: none; }
  .svc-card__head-actions { gap: var(--space-1); }
}
</style>
