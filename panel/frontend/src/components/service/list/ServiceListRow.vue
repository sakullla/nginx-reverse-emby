<template>
  <ResourceRow
    class="svc-row"
    :class="{
      'svc-row--attention': hasAttention,
      'svc-row--danger': attention?.tone === 'danger',
      'svc-row--has-notice': Boolean(attention),
      'svc-row--deleting': service.status === 'deleting'
    }"
    :title="displayName"
    :to="detailRoute"
    :selectable="selectable"
    :selected="selected"
    :select-label="t('ui.table.selectRow', { name: displayName })"
    :muted="service.enabled === false"
    :data-testid="`service-row-${service.id}`"
    @update:selected="$emit('toggle-select', service.id)"
  >
    <template #leading>
      <span
        class="svc-row__kind"
        :class="service.kind === 'web' ? 'i-ph-globe-simple' : 'i-ph-plugs-connected'"
        :title="kindLabel"
      ></span>
    </template>

    <template #badges>
      <BaseBadge v-if="portModeLabel" tone="neutral" size="sm" mono>{{ portModeLabel }}</BaseBadge>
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
    </template>

    <template #subtitle>
      <span class="svc-row__address">
        <span class="svc-row__address-text" :title="entryAddress">{{ entryAddress || '—' }}</span>
        <button
          v-if="entryAddress"
          type="button"
          class="svc-row__icon-btn"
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

      <span
        v-if="attention"
        class="svc-row__notice"
        :class="`svc-row__notice--${attention.tone}`"
        data-testid="service-row-attention"
      >
        <span class="svc-row__notice-icon" :class="attentionIcon" aria-hidden="true"></span>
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
          data-testid="service-row-attention-action"
          @click="handleAttentionAction"
        >{{ attention.action.label }}</button>
      </span>
    </template>

    <template #meta>
      <span
        class="svc-row__backend"
        :title="`${t('serviceCenter.fields.backends')}: ${backendsSummary}`"
        data-testid="service-row-backend"
      >
        <span class="svc-row__backend-arrow" aria-hidden="true">→</span>
        <span class="svc-row__backend-text">{{ backendsSummary }}</span>
      </span>

      <span
        v-if="showRouteInfo || certInfo.applicable"
        class="svc-row__route"
        :class="{ 'svc-row__route--cert-only': !showRouteInfo }"
        data-testid="service-row-route"
      >
        <template v-if="showRouteInfo">
          <BaseBadge :tone="pathInfo.tone" size="sm">{{ pathInfo.label }}</BaseBadge>
          <span class="svc-row__nodes" :title="nodesText">{{ nodesText }}</span>
        </template>
        <span
          v-if="certInfo.applicable"
          class="svc-row__cert"
          :class="[`svc-row__cert--${certInfo.tone}`, certIcon]"
          :title="certTitle"
          role="img"
          :aria-label="certTitle"
          data-testid="service-row-cert"
        ></span>
      </span>

      <span v-if="trafficStatsEnabled" class="svc-row__traffic" data-testid="service-row-traffic">
        <TrafficBar
          v-if="trafficState?.state === 'ready' && trafficState.bucket"
          compact
          :accounted="trafficState.bucket.accounted_bytes"
          :rx="trafficState.bucket.rx_bytes"
          :tx="trafficState.bucket.tx_bytes"
          :node-total="trafficState.nodeTotal"
          @click="$emit('open-traffic', service)"
        />
        <span v-else class="svc-row__muted">{{ t('serviceCenter.traffic.noData') }}</span>
      </span>
    </template>

    <template #status>
      <ServiceStatusBadge :service="service" size="sm" />
    </template>

    <template #actions>
      <BaseSwitch
        v-if="service.status !== 'deleting'"
        :model-value="service.enabled === true"
        size="sm"
        :disabled="toggling"
        :aria-label="t('serviceCenter.actions.toggleEnabled', { name: displayName })"
        data-testid="service-row-toggle"
        @update:model-value="$emit('toggle-enabled', service, $event)"
      />
      <button
        v-if="service.status !== 'deleting'"
        type="button"
        class="svc-row__edit-btn"
        :aria-label="t('serviceCenter.actions.edit')"
        :title="t('serviceCenter.actions.edit')"
        data-testid="service-row-edit"
        @click="$emit('edit', service)"
      >
        <span class="i-ph-pencil-simple" aria-hidden="true"></span>
      </button>
      <BaseMenu
        :items="menuItems"
        variant="icon"
        :aria-label="t('serviceCenter.actions.more')"
        align="end"
        @select="handleMenuSelect"
      />
    </template>
  </ResourceRow>
</template>

<script setup>
import { computed, onBeforeUnmount, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseMenu, BaseSwitch, ResourceRow } from '../../base'
import TrafficBar from '../../traffic/TrafficBar.vue'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import { copyText } from '../../../utils/clipboard.js'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  isSingleNodeCluster,
  safeHttpHref,
  serviceAttentionSummary,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateInfo,
  serviceDisplayName,
  serviceEntrySummary,
  serviceHasNeedsUpgrade,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  serviceNeedsAttention,
  servicePathInfo,
  servicePortModeLabel
} from './servicePresenter.js'

const MAX_TAGS = 2

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  singleNode: { type: Boolean, default: undefined },
  trafficState: { type: Object, default: null },
  trafficStatsEnabled: { type: Boolean, default: true },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  toggling: { type: Boolean, default: false }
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
  'open-traffic'
])

const { t } = useI18n()

const detailRoute = computed(() => ({ name: 'service-detail', params: { id: String(props.service.id) } }))
const displayName = computed(() => serviceDisplayName(props.service, t))
const kindLabel = computed(() => serviceKindLabel(props.service, t))
const portModeLabel = computed(() => servicePortModeLabel(props.service, t))
const entryAddress = computed(() => serviceEntrySummary(props.service))
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const pathInfo = computed(() => servicePathInfo(props.service, t))
const backendsSummary = computed(() => serviceBackendsSummary(props.service, t))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))
const canRetry = computed(() => serviceCanRetry(props.service))
const attention = computed(() => serviceAttentionSummary(props.service, t))
const hasAttention = computed(() => serviceNeedsAttention(props.service) || needsUpgrade.value)

const isSingleNode = computed(() => (
  props.singleNode === undefined ? isSingleNodeCluster(props.agents) : props.singleNode
))

const isSimpleDirect = computed(() => {
  const mode = pathInfo.value.mode
  const sameNode = !props.service?.service_agent_id || props.service.service_agent_id === props.service?.entry_agent_id
  return sameNode && (mode === 'direct' || mode === 'auto')
})

// Single-node direct services hide redundant node/direct badges to save horizontal room.
const showRouteInfo = computed(() => !(isSingleNode.value && isSimpleDirect.value))

const upgradeNodeLink = computed(() => {
  const nodes = serviceNeedsUpgradeNodes(props.service)
  const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? `/agents/${encodeURIComponent(targetId)}` : '/agents'
})

const attentionIcon = computed(() => {
  if (attention.value?.tone === 'danger') return 'i-ph-warning-circle'
  if (attention.value?.tone === 'warning') return 'i-ph-warning'
  return 'i-ph-info'
})

const tags = computed(() => (Array.isArray(props.service?.tags) ? props.service.tags.filter(Boolean) : []))
const visibleTags = computed(() => tags.value.slice(0, MAX_TAGS))
const hiddenTags = computed(() => tags.value.slice(MAX_TAGS))

const nodesText = computed(() => {
  const entry = findAgentName(props.service?.entry_agent_id, props.agents) || '—'
  const sid = props.service?.service_agent_id
  if (!sid || sid === props.service?.entry_agent_id) return entry
  return `${entry} → ${findAgentName(sid, props.agents)}`
})

const certIcon = computed(() => (
  certInfo.value.tone === 'danger' ? 'i-ph-lock-simple-open' : 'i-ph-lock-simple'
))

const certTitle = computed(() => {
  const label = `${t('serviceCenter.fields.certificate')}: ${certInfo.value.label}`
  return certInfo.value.detail ? `${label} — ${certInfo.value.detail}` : label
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
.svc-row__kind {
  width: 1.125rem;
  height: 1.125rem;
}

.svc-row--attention :deep(.resource-row__leading) {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.svc-row--danger :deep(.resource-row__leading) {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.svc-row--deleting {
  opacity: 0.72;
}

.svc-row--has-notice :deep(.resource-row__subtitle) {
  display: flex;
  flex-direction: column;
  gap: 3px;
  white-space: normal;
  overflow: visible;
}

.svc-row__tag {
  display: inline-flex;
  align-items: center;
  height: 1.25rem;
  max-width: 8rem;
  padding: 0 var(--space-1-5);
  border: 0;
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  cursor: pointer;
}

button.svc-row__tag:hover {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

button.svc-row__tag:focus-visible,
.svc-row__icon-btn:focus-visible,
.svc-row__edit-btn:focus-visible,
.svc-row__notice-action:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.svc-row__tag--more {
  cursor: default;
}

.svc-row__address {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  max-width: 100%;
  min-width: 0;
  vertical-align: middle;
}

.svc-row__address-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-secondary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.svc-row__icon-btn {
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
  text-decoration: none;
}

.svc-row__icon-btn > span {
  width: 0.875rem;
  height: 0.875rem;
}

.svc-row__icon-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

.svc-row__notice {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  max-width: 100%;
  min-width: 0;
  height: 1.25rem;
  padding: 0 var(--space-2);
  border-radius: var(--radius-sm);
  font-size: var(--text-xs);
  line-height: 1.25rem;
  align-self: flex-start;
}

.svc-row__notice--danger {
  background: var(--color-danger-50);
  color: var(--color-danger-text);
}

.svc-row__notice--warning {
  background: var(--color-warning-50);
  color: var(--color-warning-text);
}

.svc-row__notice--info {
  background: var(--color-info-50);
  color: var(--color-info-text);
}

.svc-row__notice-icon {
  flex-shrink: 0;
  width: 0.8125rem;
  height: 0.8125rem;
}

.svc-row__notice-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__notice-action {
  flex-shrink: 0;
  padding: 0 var(--space-1);
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: var(--font-semibold);
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
  white-space: nowrap;
}

.svc-row__notice-action:hover {
  background: color-mix(in srgb, currentColor 12%, transparent);
}

.svc-row__backend {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  width: 11rem;
  min-width: 0;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
}

.svc-row__backend-arrow {
  flex-shrink: 0;
  color: var(--color-text-muted);
}

.svc-row__backend-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.svc-row__route {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  min-width: 0;
  max-width: 14rem;
}

.svc-row__route--cert-only {
  max-width: none;
}

.svc-row__nodes {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--text-xs);
}

.svc-row__cert {
  flex-shrink: 0;
  width: 0.9375rem;
  height: 0.9375rem;
  color: var(--color-text-muted);
}

.svc-row__cert--success { color: var(--color-success-text); }
.svc-row__cert--warning { color: var(--color-warning-text); }
.svc-row__cert--danger { color: var(--color-danger-text); }
.svc-row__cert--primary { color: var(--color-primary); }

.svc-row__traffic {
  display: inline-flex;
  align-items: center;
  width: 7.5rem;
}

.svc-row__traffic :deep(.traffic-bar--compact) {
  width: 100%;
}

.svc-row__muted {
  color: var(--color-text-muted);
  font-size: var(--text-xs);
}

.svc-row__edit-btn {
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
  transition: background-color var(--duration-fast) var(--ease-default), color var(--duration-fast) var(--ease-default);
}

.svc-row__edit-btn > span {
  width: 0.9375rem;
  height: 0.9375rem;
}

.svc-row__edit-btn:hover {
  background: var(--color-bg-hover);
  color: var(--color-primary);
}

/* 1024px-1279px: drop traffic bar first while keeping backend target visible. */
@media (max-width: 1279px) {
  .svc-row__traffic {
    display: none;
  }

  .svc-row__backend {
    width: auto;
    max-width: 10rem;
    flex: 0 1 10rem;
  }

  .svc-row__route {
    max-width: 10.5rem;
  }
}

/* Below 900px: collapse inline backend column to keep narrow tablets uncluttered. */
@media (max-width: 899px) {
  .svc-row__backend {
    display: none;
  }
}

/* Desktop: keep the name/address column readable and tags on one line. */
@media (min-width: 641px) {
  .svc-row :deep(.resource-row__main) {
    flex: 1 1 12.5rem;
    min-width: 11rem;
  }

  .svc-row :deep(.resource-row__badges) {
    flex: 0 4 auto;
    flex-wrap: nowrap;
    overflow: hidden;
  }

  .svc-row__route {
    flex: 0 1 auto;
  }
}

/* Phones: line 1 holds the name, tags and address next to the switch and
   menu; status, path and nodes share line 2. */
@media (max-width: 640px) {
  .svc-row::after {
    content: '';
    order: 9;
    flex: 0 0 100%;
    height: 0;
    margin-top: calc(-1 * var(--space-1-5));
  }

  .svc-row :deep(.resource-row__main) {
    flex: 1 1 0;
  }

  .svc-row :deep(.resource-row__status) {
    order: 10;
    margin-left: var(--row-indent);
  }

  .svc-row :deep(.resource-row__meta) {
    order: 11;
    flex: 1 1 0;
    min-width: 0;
    margin-left: 0;
    max-width: none;
  }

  .svc-row :deep(.resource-row__title) {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .svc-row__address-text {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .svc-row__route {
    max-width: 100%;
  }

  .svc-row__edit-btn {
    display: none;
  }
}

@media (prefers-reduced-motion: reduce) {
  .svc-row__edit-btn {
    transition: none;
  }
}
</style>
