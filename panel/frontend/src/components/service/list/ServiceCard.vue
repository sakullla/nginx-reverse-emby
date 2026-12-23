<template>
  <article
    class="svc-card"
    :class="{
      'svc-card--selected': selected,
      'svc-card--disabled': service.enabled === false,
      'svc-card--deleting': service.status === 'deleting',
      'svc-card--attention': hasAttention,
      'svc-card--danger': attention?.tone === 'danger',
      'svc-card--warning': attention?.tone === 'warning',
      'svc-card--info': attention?.tone === 'info'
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

    <div class="svc-card__entry-row" data-testid="service-card-entry">
      <div class="svc-card__entry-box">
        <span v-if="portModeLabel" class="svc-card__mode">{{ portModeLabel }}</span><template v-if="portModeLabel && displayAddress">{{ ' ' }}</template><span class="svc-card__entry-text" :title="displayAddress">{{ displayAddress || '—' }}</span>
        <button
          v-if="entryAddress"
          type="button"
          class="svc-card__icon-btn"
          :class="{ 'svc-card__icon-btn--copied': copied }"
          :aria-label="copyLabel"
          :title="copyLabel"
          data-testid="service-card-copy"
          @click="copyAddress"
        >
          <span :class="copied ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
        </button>
      </div>
      <a
        v-if="openHref"
        class="svc-card__open-link"
        :href="openHref"
        target="_blank"
        rel="noopener noreferrer"
        :title="t('serviceCenter.actions.openEntry')"
        data-testid="service-card-open"
      >
        {{ t('serviceCenter.actions.open') }}
        <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
      </a>
    </div>

    <div class="svc-card__meta">
      <span
        class="svc-card__backend"
        :title="`${t('serviceCenter.fields.backends')}: ${backendsSummary}`"
        data-testid="service-card-backend"
      >
        <span class="svc-card__backend-arrow" aria-hidden="true">→</span>
        <span class="svc-card__backend-text">{{ backendsSummary }}</span>
      </span>
      <span v-if="showRouteInfo" class="svc-card__route">
        <button
          v-if="service.entry_agent_id"
          type="button"
          class="svc-card__nodes svc-card__nodes-btn"
          :title="nodesTitle"
          data-testid="service-card-nodes"
          @click="$emit('select-node', service.entry_agent_id)"
        >
          {{ nodesText }}
        </button>
        <span v-else class="svc-card__nodes" :title="nodesTitle" data-testid="service-card-nodes">
          {{ nodesText }}
        </span>
        <span class="svc-card__path" :class="`svc-card__path--${pathBadge.tone}`">{{ pathBadge.label }}</span>
      </span>
    </div>

    <div v-if="trafficStatsEnabled" class="svc-card__traffic" data-testid="service-card-traffic">
      <span class="svc-card__traffic-label">{{ t('serviceCenter.fields.cycleTraffic') }}</span>
      <button
        v-if="traffic"
        type="button"
        class="svc-card__traffic-value"
        @click="$emit('open-traffic', service)"
      >{{ formatBytes(traffic.usedBytes) }}</button>
      <span v-else class="svc-card__traffic-nodata" data-testid="service-card-traffic-nodata">{{ t('serviceCenter.traffic.noData') }}</span>
    </div>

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
        :to="detailRoute"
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

    <div v-if="cardTags.length" class="svc-card__footer">
      <div class="svc-card__tags">
        <button
          v-for="tag in cardTags.slice(0, 3)"
          :key="tag"
          type="button"
          class="svc-card__tag"
          :title="t('serviceCenter.filters.filterByTag', { tag })"
          data-testid="service-card-tag"
          @click="$emit('select-tag', tag)"
        >
          #{{ tag }}
        </button>
        <span v-if="cardTags.length > 3" class="svc-card__tag svc-card__tag--more">+{{ cardTags.length - 3 }}</span>
      </div>
    </div>
  </article>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseButton, BaseMenu, BaseSwitch } from '../../base'
import { copyText } from '../../../utils/clipboard.js'
import { formatBytes } from '../../../utils/trafficStats.js'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import { useI18n } from '../../../i18n'
import {
  safeHttpHref,
  serviceAgentRoute,
  serviceAttentionSummary,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateDisplay,
  serviceDisplayName,
  serviceDisplayTags,
  serviceClientAddress,
  serviceHasNeedsUpgrade,
  serviceKindLabel,
  serviceNeedsAttention,
  serviceCycleTraffic,
  serviceNeedsUpgradeNodes,
  serviceNodeName,
  serviceNodesRouteText,
  servicePathBadge,
  servicePortModeLabel
} from './servicePresenter.js'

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

const detailRoute = computed(() => ({ name: 'service-detail', params: { id: String(props.service.id) } }))
const displayName = computed(() => serviceDisplayName(props.service, t))
const kindLabel = computed(() => serviceKindLabel(props.service, t))
const portModeLabel = computed(() => servicePortModeLabel(props.service, t))
const access = computed(() => serviceClientAddress(props.service, props.entryAgents, t))
const entryAddress = computed(() => access.value.copy)
const displayAddress = computed(() => access.value.display)
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const entryAgentLabel = computed(() => serviceNodeName(props.service, props.service?.entry_agent_id) || '—')
const nodesText = computed(() => serviceNodesRouteText(props.service))
const nodesTitle = computed(() => (
  props.service?.entry_agent_id
    ? `${nodesText.value} · ${t('serviceCenter.filters.filterByNode', { node: entryAgentLabel.value })}`
    : t('serviceCenter.fields.entryNode')
))
const pathBadge = computed(() => servicePathBadge(props.service, t))
const traffic = computed(() => serviceCycleTraffic(props.service))
const backendsSummary = computed(() => serviceBackendsSummary(props.service, t))
const certDisplay = computed(() => serviceCertificateDisplay(props.service, t))
const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))
const canRetry = computed(() => serviceCanRetry(props.service))
const attention = computed(() => serviceAttentionSummary(props.service, t))
const hasAttention = computed(() => serviceNeedsAttention(props.service) || needsUpgrade.value)
const cardTags = computed(() => serviceDisplayTags(props.service, 3).all)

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

const isSimpleDirect = computed(() => {
  const sameNode = !props.service?.service_agent_id || props.service.service_agent_id === props.service?.entry_agent_id
  return sameNode && !pathBadge.value.relay
})

const showRouteInfo = computed(() => !(props.singleNode && isSimpleDirect.value))

const upgradeNodeLink = computed(() => {
  const nodes = serviceNeedsUpgradeNodes(props.service)
  const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? serviceAgentRoute(props.service, targetId) : '/agents'
})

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
  items.push({
    id: 'delete',
    label: t('serviceCenter.actions.delete'),
    danger: true,
    separatorBefore: true
  })
  return items
})

function handleMenuSelect(item) {
  const id = typeof item === 'string' ? item : item?.id
  if (id) emit(id, props.service)
}
</script>

<style scoped>
.svc-card {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-3-5);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  transition:
    border-color var(--duration-fast) var(--ease-default),
    box-shadow var(--duration-fast) var(--ease-default),
    transform var(--duration-fast) var(--ease-default);
}

.svc-card:hover {
  border-color: var(--color-border-default);
  box-shadow: var(--shadow-surface-hover);
  transform: translateY(-1px);
}

.svc-card--selected {
  border-color: var(--color-primary);
  background: var(--color-primary-50);
  box-shadow: inset 0 0 0 1px var(--color-primary), var(--shadow-surface);
}

.svc-card--selected:hover {
  border-color: var(--color-primary);
  box-shadow: inset 0 0 0 1px var(--color-primary), var(--shadow-surface-hover);
}

.svc-card--danger:not(.svc-card--selected) {
  box-shadow: inset 3px 0 0 var(--color-danger-solid), var(--shadow-surface);
}

.svc-card--danger:not(.svc-card--selected):hover {
  box-shadow: inset 3px 0 0 var(--color-danger-solid), var(--shadow-surface-hover);
}

.svc-card--warning:not(.svc-card--selected) {
  box-shadow: inset 3px 0 0 var(--color-warning-solid), var(--shadow-surface);
}

.svc-card--warning:not(.svc-card--selected):hover {
  box-shadow: inset 3px 0 0 var(--color-warning-solid), var(--shadow-surface-hover);
}

.svc-card--info:not(.svc-card--selected) {
  box-shadow: inset 3px 0 0 var(--color-info-solid), var(--shadow-surface);
}

.svc-card--info:not(.svc-card--selected):hover {
  box-shadow: inset 3px 0 0 var(--color-info-solid), var(--shadow-surface-hover);
}

.svc-card--disabled .svc-card__name,
.svc-card--deleting {
  opacity: 0.72;
}

.svc-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  min-width: 0;
}

.svc-card__title-group {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  flex: 1 1 auto;
  min-width: 0;
}

.svc-card__check {
  display: inline-flex;
  align-items: center;
  cursor: pointer;
}

.svc-card__checkbox {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--color-primary);
}

.svc-card__kind {
  flex-shrink: 0;
  width: 1.125rem;
  height: 1.125rem;
  padding: 0.3125rem;
  border-radius: var(--radius-control);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-card--attention .svc-card__kind {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.svc-card--danger .svc-card__kind {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.svc-card__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
  letter-spacing: -0.01em;
  text-decoration: none;
}

.svc-card__name:hover {
  color: var(--color-primary);
}

.svc-card__name:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
  border-radius: var(--radius-xs);
}

.svc-card__head-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
}

.svc-card__quick-edit {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.75rem;
  height: 1.75rem;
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

.svc-card__quick-edit > span {
  width: 0.9375rem;
  height: 0.9375rem;
}

.svc-card:hover .svc-card__quick-edit,
.svc-card:focus-within .svc-card__quick-edit,
.svc-card__quick-edit:hover,
.svc-card__quick-edit:focus-visible {
  opacity: 1;
}

.svc-card__quick-edit:hover {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

.svc-card__quick-edit:focus-visible,
.svc-card__icon-btn:focus-visible,
.svc-card__open-link:focus-visible,
.svc-card__nodes-btn:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-card__toggle-slot {
  display: inline-flex;
  align-items: center;
}

@media (hover: none) {
  .svc-card__quick-edit {
    opacity: 1;
  }
}

.svc-card__status-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
}

.svc-card__cert {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  padding: 1px var(--space-2);
  border-radius: var(--radius-full);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.svc-card__cert > span {
  flex-shrink: 0;
  width: 0.8125rem;
  height: 0.8125rem;
}

.svc-card__cert--success { background: var(--color-bg-subtle); color: var(--color-text-secondary); }
.svc-card__cert--success > span { color: var(--color-success-text); }
.svc-card__cert--warning { background: var(--color-warning-50); color: var(--color-warning-text); }
.svc-card__cert--danger { background: var(--color-danger-50); color: var(--color-danger-text); }
.svc-card__cert--primary { background: var(--color-primary-50); color: var(--color-primary); }

.svc-card__entry-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-card__entry-box {
  display: flex;
  align-items: center;
  gap: var(--space-1-5);
  flex: 1 1 auto;
  min-width: 0;
  padding: var(--space-1) var(--space-2);
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-md);
  background: var(--color-bg-subtle);
}

.svc-card__mode {
  flex-shrink: 0;
  padding: 0 var(--space-1);
  border-radius: var(--radius-xs);
  background: var(--color-bg-surface);
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: 0.6875rem;
  line-height: 1.125rem;
}

.svc-card__entry-text {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-card__icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 1.375rem;
  height: 1.375rem;
  padding: 0;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.svc-card__icon-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

.svc-card__icon-btn--copied,
.svc-card__icon-btn--copied:hover {
  color: var(--color-success-text);
}

.svc-card__open-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  padding: 2px var(--space-1-5);
  border-radius: var(--radius-sm);
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.svc-card__open-link:hover {
  background: var(--color-primary-50);
  text-decoration: none;
}

.svc-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.svc-card__route {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 100%;
}

.svc-card__nodes {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-card__nodes-btn {
  padding: 0;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-default);
}

.svc-card__nodes-btn:hover {
  color: var(--color-primary);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.svc-card__path {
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

.svc-card__path--primary {
  border-color: color-mix(in srgb, var(--color-primary) 26%, transparent);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-card__path--warning {
  border-color: var(--color-warning-border);
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.svc-card__backend {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex: 1 1 8rem;
  min-width: 0;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.svc-card__backend-arrow {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.svc-card__backend-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-card__traffic {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  font-size: var(--text-xs);
}

.svc-card__traffic :deep(.traffic-bar--compact) {
  flex: 1 1 auto;
}

.svc-card__traffic-label {
  color: var(--color-text-tertiary);
}

.svc-card__traffic-nodata {
  color: var(--color-text-muted);
}

.svc-card__notice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-2);
  padding: var(--space-1-5) var(--space-2-5);
  border-radius: var(--radius-md);
  font-size: var(--text-xs);
}

.svc-card__notice--info { background: var(--color-info-50); color: var(--color-info-text); }
.svc-card__notice--warning { background: var(--color-warning-50); color: var(--color-warning-text); }
.svc-card__notice--danger { background: var(--color-danger-50); color: var(--color-danger-text); }

.svc-card__notice-text {
  min-width: 0;
  overflow-wrap: anywhere;
}

.svc-card__notice-link {
  flex-shrink: 0;
  color: inherit;
  font-weight: var(--font-semibold);
}

.svc-card__footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding-top: var(--space-1-5);
  border-top: 1px solid var(--color-border-subtle);
  margin-top: auto;
}

.svc-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  min-width: 0;
}

.svc-card__tag {
  padding: 0 0.375rem;
  height: 1.1875rem;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--color-text-muted);
  font: inherit;
  font-size: 0.6875rem;
  cursor: pointer;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.svc-card__tag:hover {
  border-color: color-mix(in srgb, var(--color-primary) 35%, transparent);
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-card__tag:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

@media (prefers-reduced-motion: reduce) {
  .svc-card,
  .svc-card__quick-edit,
  .svc-card__icon-btn,
  .svc-card__open-link,
  .svc-card__tag,
  .svc-card__nodes-btn {
    transition: none;
  }

  .svc-card:hover {
    transform: none;
  }
}

.svc-card__traffic-value {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--color-text-primary);
  font: inherit;
  font-size: var(--text-xs);
  font-variant-numeric: tabular-nums;
  cursor: pointer;
}

.svc-card__traffic-value:hover {
  color: var(--color-primary);
}

.svc-card__traffic-value:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-card__tag--more {
  cursor: default;
}
</style>
