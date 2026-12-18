<template>
  <article
    class="svc-card"
    :class="{
      'svc-card--selected': selected,
      'svc-card--disabled': service.enabled === false,
      'svc-card--deleting': service.status === 'deleting',
      'svc-card--attention': hasAttention
    }"
    :data-testid="`service-card-${service.id}`"
  >
    <div class="svc-card__head">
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
        :to="{ name: 'service-detail', params: { id: String(service.id) } }"
        data-testid="service-card-link"
      >
        {{ displayName }}
      </RouterLink>
      <BaseBadge v-if="portModeLabel" tone="neutral" size="sm" mono>{{ portModeLabel }}</BaseBadge>

      <div class="svc-card__head-actions">
        <ServiceStatusBadge :service="service" size="sm" />
        <BaseSwitch
          v-if="service.status !== 'deleting'"
          :model-value="service.enabled === true"
          size="sm"
          :disabled="toggling"
          :aria-label="t('serviceCenter.actions.toggleEnabled', { name: displayName })"
          data-testid="service-card-toggle"
          @update:model-value="$emit('toggle-enabled', service, $event)"
        />
        <BaseMenu
          :items="menuItems"
          variant="icon"
          :aria-label="t('serviceCenter.actions.more')"
          align="end"
          @select="handleMenuSelect"
        />
      </div>
    </div>

    <div class="svc-card__entry-row">
      <CopyField
        class="svc-card__entry"
        :value="entryAddress"
        :label="t('serviceCenter.fields.entryAddress')"
        inline
        mono
        data-testid="service-card-entry"
      />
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
      <BaseBadge :tone="pathInfo.tone" size="sm">{{ pathInfo.label }}</BaseBadge>
      <span class="svc-card__nodes" :title="t('serviceCenter.fields.entryNode')">
        {{ entryAgentLabel }}<template v-if="serviceAgentLabel"> → {{ serviceAgentLabel }}</template>
      </span>
      <BaseBadge
        v-if="certInfo.applicable"
        :tone="certInfo.tone"
        size="sm"
        :title="certInfo.detail || undefined"
      >
        {{ certInfo.label }}
      </BaseBadge>
      <span class="svc-card__backend" :title="`${t('serviceCenter.fields.backends')}: ${backendsSummary}`">{{ backendsSummary }}</span>
    </div>

    <div v-if="trafficState && trafficState.state !== 'disabled'" class="svc-card__traffic" data-testid="service-card-traffic">
      <span class="svc-card__traffic-label">{{ t('serviceCenter.fields.traffic') }}</span>
      <TrafficBar
        v-if="trafficState.state === 'ready' && trafficState.bucket"
        compact
        :accounted="trafficState.bucket.accounted_bytes"
        :rx="trafficState.bucket.rx_bytes"
        :tx="trafficState.bucket.tx_bytes"
        :node-total="trafficState.nodeTotal"
        @click="$emit('open-traffic', service)"
      />
      <span v-else class="svc-card__traffic-nodata" data-testid="service-card-traffic-nodata">{{ t('serviceCenter.traffic.noData') }}</span>
    </div>

    <div v-if="noticeText" class="svc-card__notice" :class="`svc-card__notice--${noticeTone}`" data-testid="service-card-notice">
      <span class="svc-card__notice-text">{{ noticeText }}</span>
      <RouterLink
        v-if="needsUpgrade"
        class="svc-card__notice-link"
        :to="upgradeNodeLink"
        data-testid="service-card-upgrade-link"
      >
        {{ t('serviceCenter.needsUpgrade.viewGuide') }}
      </RouterLink>
      <BaseButton
        v-else-if="canRetry && service.status !== 'pending'"
        variant="ghost"
        size="sm"
        data-testid="service-card-retry"
        @click="$emit('retry', service)"
      >
        {{ t('serviceCenter.actions.retry') }}
      </BaseButton>
    </div>

    <div v-if="service.tags?.length" class="svc-card__tags">
      <button
        v-for="tag in service.tags"
        :key="tag"
        type="button"
        class="svc-card__tag"
        :title="t('serviceCenter.filters.filterByTag', { tag })"
        data-testid="service-card-tag"
        @click="$emit('select-tag', tag)"
      >
        #{{ tag }}
      </button>
    </div>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { BaseBadge, BaseButton, BaseMenu, BaseSwitch, CopyField } from '../../base'
import TrafficBar from '../../traffic/TrafficBar.vue'
import ServiceStatusBadge from './ServiceStatusBadge.vue'
import { useI18n } from '../../../i18n'
import {
  findAgentName,
  safeHttpHref,
  serviceBackendsSummary,
  serviceCanRetry,
  serviceCertificateInfo,
  serviceDisplayName,
  serviceEntrySummary,
  serviceHasNeedsUpgrade,
  serviceKindLabel,
  serviceNeedsUpgradeNodes,
  servicePathInfo,
  servicePortModeLabel
} from './servicePresenter.js'

const props = defineProps({
  service: { type: Object, required: true },
  agents: { type: Array, default: () => [] },
  trafficState: { type: Object, default: null },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  toggling: { type: Boolean, default: false }
})

const emit = defineEmits([
  'toggle-select',
  'toggle-enabled',
  'edit',
  'diagnose',
  'retry',
  'delete',
  'select-tag',
  'open-traffic'
])

const { t } = useI18n()

const displayName = computed(() => serviceDisplayName(props.service, t))
const kindLabel = computed(() => serviceKindLabel(props.service, t))
const portModeLabel = computed(() => servicePortModeLabel(props.service, t))
const entryAddress = computed(() => serviceEntrySummary(props.service))
const openHref = computed(() => (props.service?.kind === 'web' ? safeHttpHref(props.service?.entry?.frontend_url) : ''))
const entryAgentLabel = computed(() => findAgentName(props.service?.entry_agent_id, props.agents) || '—')
const serviceAgentLabel = computed(() => {
  const sid = props.service?.service_agent_id
  if (!sid || sid === props.service?.entry_agent_id) return ''
  return findAgentName(sid, props.agents)
})
const pathInfo = computed(() => servicePathInfo(props.service, t))
const backendsSummary = computed(() => serviceBackendsSummary(props.service, t))
const certInfo = computed(() => serviceCertificateInfo(props.service, t))
const needsUpgrade = computed(() => serviceHasNeedsUpgrade(props.service))
const canRetry = computed(() => serviceCanRetry(props.service))
const hasAttention = computed(() => ['failed', 'degraded', 'blocked'].includes(props.service?.status) || needsUpgrade.value)

const upgradeNodeLink = computed(() => {
  const nodes = serviceNeedsUpgradeNodes(props.service)
  const targetId = nodes[0]?.agent_id || props.service?.entry_agent_id
  return targetId ? `/agents/${encodeURIComponent(targetId)}` : '/agents'
})

const noticeTone = computed(() => {
  if (props.service?.status === 'failed') return 'danger'
  if (needsUpgrade.value || props.service?.status === 'degraded' || props.service?.status === 'deleting') return 'warning'
  return 'info'
})

const noticeText = computed(() => {
  if (props.service?.status === 'deleting') return t('serviceCenter.deleting.cardNotice')
  if (needsUpgrade.value) return t('serviceCenter.needsUpgrade.cardNotice')
  if (props.service?.cutover) {
    return props.service.cutover.mode === 'parallel'
      ? t('serviceCenter.cutover.cardParallelNotice')
      : t('serviceCenter.cutover.cardReplaceNotice')
  }
  if (props.service?.status === 'failed' || props.service?.status === 'degraded') {
    return props.service.status_reason || t('serviceCenter.status.attentionFallback')
  }
  return ''
})

const menuItems = computed(() => {
  const items = [
    { id: 'edit', label: t('serviceCenter.actions.editSettings') },
    { id: 'diagnose', label: t('serviceCenter.actions.diagnose'), disabled: props.service?.status === 'deleting' }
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
  gap: var(--space-2-5);
  min-width: 0;
  padding: var(--space-3-5) var(--space-4);
  border-radius: var(--radius-card);
  background: var(--color-bg-surface);
  box-shadow: var(--shadow-surface);
  transition: box-shadow var(--duration-fast) var(--ease-default);
}

.svc-card:hover {
  box-shadow: var(--shadow-surface-hover);
}

.svc-card--selected {
  background: var(--color-primary-50);
  box-shadow: inset 0 0 0 1.5px var(--color-primary), var(--shadow-surface);
}

.svc-card--disabled .svc-card__name,
.svc-card--deleting {
  opacity: 0.72;
}

.svc-card__head {
  display: flex;
  align-items: center;
  gap: var(--space-2);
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
  color: var(--color-primary);
}

.svc-card--attention .svc-card__kind {
  color: var(--color-warning-text);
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

.svc-card__name:hover {
  color: var(--color-primary);
}

.svc-card__head-actions {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-left: auto;
  flex-shrink: 0;
}

.svc-card__entry-row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.svc-card__entry {
  flex: 1 1 auto;
  min-width: 0;
}

.svc-card__open-link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  flex-shrink: 0;
  color: var(--color-primary);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  text-decoration: none;
}

.svc-card__open-link:hover {
  text-decoration: underline;
}

.svc-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--space-1-5) var(--space-2);
  min-width: 0;
  color: var(--color-text-secondary);
  font-size: var(--text-xs);
}

.svc-card__nodes {
  min-width: 0;
}

.svc-card__backend {
  flex: 1 1 8rem;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-tertiary);
  font-family: var(--font-mono);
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

.svc-card__tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
}

.svc-card__tag {
  padding: 0 var(--space-1-5);
  height: 1.25rem;
  border: 0;
  border-radius: var(--radius-pill);
  background: var(--color-bg-subtle);
  color: var(--color-text-tertiary);
  font: inherit;
  font-size: var(--text-xs);
  cursor: pointer;
}

.svc-card__tag:hover {
  background: var(--color-primary-50);
  color: var(--color-primary);
}

.svc-card__tag:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}
</style>
