<template>
  <li
    class="svc-row"
    :class="{
      'svc-row--selectable': selectable,
      'svc-row--selected': selected,
      'svc-row--muted': service.enabled === false,
      'svc-row--deleting': service.status === 'deleting',
      'svc-row--danger': attention?.tone === 'danger',
      'svc-row--warning': attention?.tone === 'warning',
      'svc-row--info': attention?.tone === 'info'
    }"
    :data-testid="`service-row-${service.id}`"
  >
    <span v-if="selectable" class="svc-row__select">
      <input
        type="checkbox"
        class="svc-row__checkbox"
        :checked="selected"
        :aria-label="t('ui.table.selectRow', { name: displayName })"
        data-testid="resource-row-select"
        @change="$emit('toggle-select', service.id)"
      />
    </span>

    <!-- Status -->
    <span class="svc-row__status" data-testid="service-row-status">
      <ServiceStatusBadge :service="service" size="sm" :show-cutover="false" />
    </span>

    <!-- Name + access address (copy / open), tags, attention -->
    <div class="svc-row__main">
      <div class="svc-row__title-line">
        <span
          class="svc-row__kind"
          :class="service.kind === 'web' ? 'i-ph-globe-simple' : 'i-ph-plugs-connected'"
          role="img"
          :aria-label="kindLabel"
          :title="kindLabel"
        ></span>
        <RouterLink class="svc-row__name" :to="detailRoute" :title="displayName" data-testid="resource-row-title">{{ displayName }}</RouterLink>
        <button
          v-for="tag in visibleTags"
          :key="tag"
          type="button"
          class="svc-row__tag"
          :title="t('serviceCenter.filters.filterByTag', { tag })"
          data-testid="service-row-tag"
          @click="$emit('select-tag', tag)"
        >#{{ tag }}</button>
        <span
          v-if="hiddenTags.length"
          class="svc-row__tag svc-row__tag--more"
          :title="hiddenTags.map((tag) => `#${tag}`).join(' ')"
        >+{{ hiddenTags.length }}</span>
      </div>
      <div class="svc-row__address">
        <span v-if="portModeLabel" class="svc-row__mode">{{ portModeLabel }}</span><template v-if="portModeLabel && displayAddress">{{ ' ' }}</template><span class="svc-row__address-text" :title="displayAddress">{{ displayAddress || '—' }}</span>
        <span v-if="entryAddress || openHref" class="svc-row__address-actions">
          <button
            v-if="entryAddress"
            type="button"
            class="svc-row__icon-btn"
            :class="{ 'svc-row__icon-btn--copied': copied }"
            :aria-label="copyLabel"
            :title="copyLabel"
            data-testid="service-row-copy"
            @click="copyAddress"
          >
            <span :class="copied ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
          </button>
          <a
            v-if="openHref"
            class="svc-row__icon-btn"
            :href="openHref"
            target="_blank"
            rel="noopener noreferrer"
            :aria-label="t('serviceCenter.actions.openEntry')"
            :title="t('serviceCenter.actions.openEntry')"
            data-testid="service-row-open"
          >
            <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
          </a>
        </span>
      </div>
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
          :to="detailRoute"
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

    <div class="svc-row__facts" :class="{ 'svc-row__facts--open': factsOpen }">
      <button
        type="button"
        class="svc-row__more"
        :aria-expanded="factsOpen"
        :aria-label="t('serviceCenter.guide.toggleFacts', { name: displayName })"
        data-testid="service-row-more"
        @click="factsOpen = !factsOpen"
      >
        {{ t('serviceCenter.guide.facts') }}
        <span :class="factsOpen ? 'i-ph-caret-up' : 'i-ph-caret-down'" aria-hidden="true"></span>
      </button>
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
    <span class="svc-row__cell svc-row__node" data-testid="service-row-route">
      <span class="svc-row__cell-label">{{ t('serviceCenter.fields.entryNode') }}</span>
      <button
        v-if="showNode && service.entry_agent_id"
        type="button"
        class="svc-row__node-name svc-row__node-btn"
        :title="nodesTitle"
        data-testid="service-row-node-filter"
        @click="$emit('select-node', service.entry_agent_id)"
      >{{ nodesText }}</button>
      <span v-else-if="showNode" class="svc-row__node-name" :title="nodesText">{{ nodesText }}</span>
      <span
        v-if="showPathBadge"
        class="svc-row__path"
        :class="`svc-row__path--${pathBadge.tone}`"
        data-testid="service-row-path"
      >{{ pathBadge.label }}</span>
      <span v-if="!showNode && !showPathBadge" class="svc-row__muted">—</span>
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
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseMenu, BaseSwitch } from '../../base'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import { copyText } from '../../../utils/clipboard.js'
import { formatBytes } from '../../../utils/trafficStats.js'
import { useI18n } from '../../../i18n'
import {
  formatShortDate,
  safeHttpHref,
  serviceAgentRoute,
  serviceAttentionSummary,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateDisplay,
  serviceCycleTraffic,
  serviceDisplayName,
  serviceDisplayTags,
  serviceClientAddress,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  serviceNodeName,
  serviceNodesRouteText,
  servicePathBadge,
  servicePortModeLabel
} from './servicePresenter.js'

const MAX_TAGS = 1

const props = defineProps({
  service: { type: Object, required: true },
  entryAgents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: false },
  trafficStatsEnabled: { type: Boolean, default: true },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  toggling: { type: Boolean, default: false },
  retrying: { type: Boolean, default: false }
})

const emit = defineEmits([
  'toggle-select',
  'toggle-enabled',
  'edit',
  'clone',
  'diagnose',
  'retry',
  'delete',
  'select-tag',
  'select-node',
  'open-traffic'
])

const { t } = useI18n()
const factsOpen = ref(false)

const detailRoute = computed(() => ({ name: 'service-detail', params: { id: String(props.service.id) } }))
const displayName = computed(() => serviceDisplayName(props.service, t))
const kindLabel = computed(() => serviceKindLabel(props.service, t))
const portModeLabel = computed(() => servicePortModeLabel(props.service, t))
const access = computed(() => serviceClientAddress(props.service, props.entryAgents, t))
const entryAddress = computed(() => access.value.copy)
const displayAddress = computed(() => access.value.display)
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const pathBadge = computed(() => servicePathBadge(props.service, t))
const backendsSummary = computed(() => serviceBackendsSummary(props.service, t))
const certDisplay = computed(() => serviceCertificateDisplay(props.service, t))
const canRetry = computed(() => serviceCanRetry(props.service))
const attention = computed(() => serviceAttentionSummary(props.service, t))
const traffic = computed(() => serviceCycleTraffic(props.service))

const isSimpleDirect = computed(() => {
  const sameNode = !props.service?.service_agent_id || props.service.service_agent_id === props.service?.entry_agent_id
  return sameNode && !pathBadge.value.relay
})

// Single-node direct services hide the redundant node name and 直连 badge.
const showNode = computed(() => !(props.singleNode && isSimpleDirect.value))
const showPathBadge = computed(() => !(props.singleNode && isSimpleDirect.value))

const entryAgentLabel = computed(() => serviceNodeName(props.service, props.service?.entry_agent_id) || '—')
const nodesText = computed(() => serviceNodesRouteText(props.service))
const nodesTitle = computed(() => (
  props.service?.entry_agent_id
    ? `${nodesText.value} · ${t('serviceCenter.filters.filterByNode', { node: entryAgentLabel.value })}`
    : nodesText.value
))

const upgradeNodeLink = computed(() => {
  const nodes = serviceNeedsUpgradeNodes(props.service)
  const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? serviceAgentRoute(props.service, targetId) : '/agents'
})

const displayTags = computed(() => serviceDisplayTags(props.service, MAX_TAGS))
const visibleTags = computed(() => displayTags.value.visible)
const hiddenTags = computed(() => displayTags.value.hidden)

const trafficTitle = computed(() => {
  const range = [formatShortDate(traffic.value?.cycleStart), formatShortDate(traffic.value?.cycleEnd)].filter(Boolean).join(' – ')
  return range ? `${t('serviceCenter.fields.cycleTraffic')}: ${range}` : t('serviceCenter.fields.cycleTraffic')
})

const copied = ref(false)
let copiedTimer = null
const copyLabel = computed(() => (copied.value ? t('ui.copy.copied') : t('ui.copy.copyNamed', { name: t('serviceCenter.fields.entryAddress') })))

async function copyAddress() {
  try {
    await copyText(entryAddress.value)
    copied.value = true
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => { copied.value = false }, 1600)
  } catch {
    copied.value = false
  }
}

onBeforeUnmount(() => {
  if (copiedTimer) clearTimeout(copiedTimer)
})

function handleAttentionAction() {
  const key = attention.value?.action?.key
  if (key === 'retry') emit('retry', props.service)
  else if (key === 'diagnose') emit('diagnose', props.service)
}

const menuItems = computed(() => {
  const deleting = props.service?.status === 'deleting'
  const items = [
    { id: 'edit', label: t('serviceCenter.actions.edit'), disabled: deleting },
    { id: 'clone', label: t('serviceCenter.actions.clone'), disabled: deleting },
    { id: 'diagnose', label: t('serviceCenter.actions.diagnose'), disabled: deleting }
  ]
  if (canRetry.value) {
    items.push({ id: 'retry', label: t('serviceCenter.actions.retry') })
  }
  items.push({ id: 'delete', label: t('serviceCenter.actions.delete'), danger: true, separatorBefore: true })
  return items
})

function handleMenuSelect(item) {
  const id = typeof item === 'string' ? item : item?.id
  if (id) emit(id, props.service)
}
</script>

<style scoped>
/* Dense row. Columns are shared with the list header in ServicesListPage
   through --svc-cols; below 960px of list width the row folds into two
   lines (name + address + switch/menu, then status and the other facts). */
.svc-row {
  display: grid;
  grid-template-columns: var(--svc-cols);
  align-items: center;
  column-gap: var(--space-3);
  row-gap: var(--space-1);
  box-sizing: border-box;
  min-height: 3rem;
  padding: var(--space-1) var(--space-4);
  border-bottom: 1px solid var(--color-border-subtle);
  min-width: 0;
  transition: background-color var(--duration-fast) var(--ease-default);
}

.svc-row:last-child {
  border-bottom: 0;
}

.svc-row:hover {
  background: var(--color-bg-hover);
}

.svc-row:not(.svc-row--danger):not(.svc-row--warning):not(.svc-row--info):hover {
  box-shadow: inset 2px 0 0 color-mix(in srgb, var(--color-primary) 55%, transparent);
}

.svc-row--selectable {
  grid-template-columns: 1.25rem var(--svc-cols);
}

.svc-row--selected {
  background: color-mix(in srgb, var(--color-primary) 6%, transparent);
}

.svc-row--danger {
  box-shadow: inset 2px 0 0 var(--color-danger-solid);
}

.svc-row--warning {
  box-shadow: inset 2px 0 0 var(--color-warning-solid);
}

.svc-row--info {
  box-shadow: inset 2px 0 0 var(--color-info-solid);
}

.svc-row--muted .svc-row__name,
.svc-row--muted .svc-row__address-text {
  color: var(--color-text-tertiary);
}

.svc-row--deleting {
  opacity: 0.72;
}

.svc-row__select {
  display: inline-flex;
  align-items: center;
}

.svc-row__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.svc-row__status {
  display: inline-flex;
  min-width: 0;
  overflow: hidden;
}

.svc-row__main {
  display: grid;
  gap: 1px;
  min-width: 0;
}

.svc-row__title-line {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  min-height: 1.25rem;
}

.svc-row__kind {
  flex-shrink: 0;
  width: 0.9375rem;
  height: 0.9375rem;
  color: var(--color-text-tertiary);
}

.svc-row__kind.i-ph-globe-simple {
  color: var(--color-primary);
}

.svc-row__name {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-primary);
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  letter-spacing: -0.008em;
  line-height: 1.25rem;
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__name:hover {
  color: var(--color-primary);
}

.svc-row__name:focus-visible,
.svc-row__tag:focus-visible,
.svc-row__icon-btn:focus-visible,
.svc-row__quick-edit:focus-visible,
.svc-row__notice-action:focus-visible,
.svc-row__traffic-btn:focus-visible,
.svc-row__node-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  border-radius: var(--radius-sm);
}

/* Quiet tag styling so the service title remains unmistakably primary. */
.svc-row__tag {
  flex-shrink: 1;
  max-width: 5.5rem;
  padding: 0 0.35rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-muted);
  font: inherit;
  font-size: 0.6875rem;
  font-weight: var(--font-normal);
  line-height: 1.0625rem;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

button.svc-row__tag:hover {
  border-color: color-mix(in srgb, var(--color-primary) 35%, transparent);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-row__tag--more {
  cursor: default;
}

.svc-row__address {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  line-height: 1.125rem;
}

.svc-row__mode {
  flex-shrink: 0;
  padding: 0 var(--space-1);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-xs, 4px);
  background: var(--color-bg-subtle);
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  line-height: 1rem;
}

.svc-row__address-text {
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__address-actions {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  flex-shrink: 0;
  opacity: 0.78;
  transition: opacity var(--duration-fast) var(--ease-default);
}

.svc-row:hover .svc-row__address-actions,
.svc-row:focus-within .svc-row__address-actions,
.svc-row__address-actions:has(.svc-row__icon-btn--copied) {
  opacity: 1;
}

.svc-row__icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.375rem;
  height: 1.375rem;
  margin: -2px 0;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  text-decoration: none;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.svc-row__icon-btn > span {
  width: 0.875rem;
  height: 0.875rem;
}

.svc-row__icon-btn:hover {
  background: var(--color-bg-active, var(--color-bg-hover));
  color: var(--color-primary);
}

.svc-row__icon-btn--copied,
.svc-row__icon-btn--copied:hover {
  color: var(--color-success-text);
}

@media (hover: none) {
  .svc-row__address-actions {
    opacity: 1;
  }
}

.svc-row__notice {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  font-size: var(--text-xs);
  line-height: 1rem;
}

.svc-row__notice::before {
  content: '';
  flex-shrink: 0;
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: currentColor;
}

.svc-row__notice--danger { color: var(--color-danger-text); }
.svc-row__notice--warning { color: var(--color-warning-text); }
.svc-row__notice--info { color: var(--color-info-text, var(--color-primary)); }

.svc-row__notice-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__notice-action {
  flex-shrink: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
  white-space: nowrap;
}

.svc-row__notice-action:disabled {
  opacity: 0.55;
  cursor: wait;
  text-decoration: none;
}

.svc-row__cell {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.svc-row__cell-label {
  display: none;
}

.svc-row__mono {
  min-width: 0;
  overflow: hidden;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__node-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__node-btn {
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default);
}

.svc-row__node-btn:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.svc-row__path {
  flex-shrink: 0;
  padding: 0 var(--space-1-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-muted);
  font-size: 0.6875rem;
  font-weight: var(--font-medium);
  line-height: 1.0625rem;
  white-space: nowrap;
}

.svc-row__path--primary {
  border-color: color-mix(in srgb, var(--color-primary) 26%, transparent);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-row__path--warning {
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.svc-row__traffic {
  justify-content: flex-end;
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.svc-row__traffic-btn {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-variant-numeric: tabular-nums;
  cursor: pointer;
}

.svc-row__traffic-btn:hover {
  color: var(--color-primary);
}

.svc-row__muted {
  color: var(--color-text-muted);
}

.svc-row__cert {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  min-width: 0;
  padding: 0 var(--space-1-5);
  border-radius: var(--radius-full);
  font-size: 0.72rem;
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  line-height: 1.25rem;
  white-space: nowrap;
}

.svc-row__cert > span {
  flex-shrink: 0;
  width: 0.8125rem;
  height: 0.8125rem;
}

.svc-row__cert--success {
  color: var(--color-text-secondary);
}
.svc-row__cert--success > span {
  color: var(--color-success-text);
}
.svc-row__cert--warning {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}
.svc-row__cert--danger {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}
.svc-row__cert--primary {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-row__actions {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 2px;
}

.svc-row__actions :deep(.base-menu__trigger--icon) {
  width: var(--control-height-icon-sm);
  min-height: var(--control-height-icon-sm);
}

.svc-row__quick-edit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.5rem;
  height: 1.5rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  opacity: 0.6;
  transition:
    opacity var(--duration-fast) var(--ease-default),
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.svc-row__quick-edit > span {
  width: 0.9375rem;
  height: 0.9375rem;
}

.svc-row:hover .svc-row__quick-edit,
.svc-row:focus-within .svc-row__quick-edit,
.svc-row__quick-edit:hover,
.svc-row__quick-edit:focus-visible {
  opacity: 1;
}

.svc-row__quick-edit:hover {
  background: var(--color-bg-active, var(--color-bg-hover));
  color: var(--color-primary);
}

.svc-row__toggle-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 2rem;
}

@media (hover: none) {
  .svc-row__quick-edit {
    opacity: 1;
  }
}

/* Wide: the facts wrapper does not exist for layout; its cells are grid
   columns. */
.svc-row__more {
  display: none;
}

.svc-row__facts {
  display: contents;
}

/* Two-line layout when the list is narrower than 960px: name, address and
   the switch/menu on line 1, status and the other facts on line 2. An
   attention notice adds one short line under line 1. */
@container svc-list (max-width: 960px) {
  .svc-row,
  .svc-row--selectable {
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas:
      "main main actions"
      "status facts actions";
    row-gap: 2px;
    padding: var(--space-1) var(--space-3);
  }

  /* Name and address side by side; the address wraps under the name only
     when the row is too narrow for both (phones). */
  .svc-row__main {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 1px var(--space-3);
  }

  .svc-row__title-line {
    flex: 0 1 auto;
    max-width: 100%;
  }

  .svc-row__address {
    flex: 1 1 12rem;
  }

  .svc-row__notice {
    flex: 1 0 100%;
  }

  .svc-row--selectable {
    grid-template-columns: 1.25rem auto minmax(0, 1fr) auto;
    grid-template-areas:
      "select main main actions"
      ". status facts actions";
  }

  .svc-row__select { grid-area: select; }
  .svc-row__main { grid-area: main; }
  .svc-row__actions { grid-area: actions; }
  .svc-row__status { grid-area: status; }

  .svc-row__facts {
    grid-area: facts;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px var(--space-3);
    min-width: 0;
  }

  .svc-row__cell {
    max-width: 100%;
  }

  .svc-row__backend {
    max-width: 14rem;
  }

  .svc-row__traffic {
    justify-content: flex-start;
    text-align: left;
  }

  .svc-row__quick-edit {
    opacity: 0.72;
  }

  .svc-row__toggle-slot {
    min-width: 0;
  }

  .svc-row__cell-label {
    display: inline;
    color: var(--color-text-muted);
  }

  /* The certificate text carries its own lock icon; a service without a
     certificate (ports) shows no certificate cell on the fact line. */
  .svc-row__backend .svc-row__cell-label,
  .svc-row__node .svc-row__cell-label,
  .svc-row__cert-cell .svc-row__cell-label,
  .svc-row__cert-cell--na {
    display: none;
  }
}

/* Phones: the switch/menu stay on the name line so the facts get the full
   row width under it. */
@container svc-list (max-width: 560px) {
  .svc-row,
  .svc-row--selectable {
    grid-template-areas:
      "main main actions"
      "status facts facts";
    align-items: start;
  }

  .svc-row--selectable {
    grid-template-areas:
      "select main main actions"
      ". status facts facts";
  }

  .svc-row__title-line {
    flex: 1 0 100%;
  }

  .svc-row__tag {
    max-width: 27%;
    border: 0;
    padding: 0;
  }

  .svc-row__icon-btn {
    width: 1.75rem;
    height: 1.75rem;
  }

  .svc-row__more {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    min-height: 1.75rem;
    border: 0;
    padding: 0 var(--space-1);
    background: transparent;
    color: var(--color-primary);
    font: inherit;
    font-size: var(--text-xs);
    cursor: pointer;
  }

  .svc-row__more:focus-visible {
    outline: 2px solid var(--color-primary);
    outline-offset: 1px;
  }

  .svc-row__facts:not(.svc-row__facts--open) .svc-row__cell {
    display: none;
  }

  .svc-row__facts--open .svc-row__cell:not(.svc-row__cert-cell--na) {
    flex-basis: 100%;
    max-width: 100%;
  }

  .svc-row__facts--open .svc-row__cell-label {
    display: inline;
  }

  .svc-row__status {
    padding-top: 3px;
  }

  .svc-row__notice-text {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .svc-row__select,
  .svc-row__status {
    align-self: start;
  }
}

@media (prefers-reduced-motion: reduce) {
  .svc-row,
  .svc-row__tag,
  .svc-row__address-actions,
  .svc-row__icon-btn,
  .svc-row__quick-edit,
  .svc-row__node-btn {
    transition: none;
  }
}
</style>
